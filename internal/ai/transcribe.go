package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	transcriptionProviderSetting = "ai_transcription_provider_id"
	transcriptionModelSetting    = "ai_transcription_model"

	maxTranscriptionAudioBytes    = 25 * 1024 * 1024
	maxTranscriptionResponseBytes = 4 * 1024 * 1024
	transcriptionTimeout          = 90 * time.Second
)

// TranscriptionConfig reports the configured speech-to-text provider/model.
type TranscriptionConfig struct {
	ProviderID   int64  `json:"providerId"`
	ProviderName string `json:"providerName"`
	Model        string `json:"model"`
	Configured   bool   `json:"configured"`
}

// TranscriptionResult is the text returned by one transcription request.
type TranscriptionResult struct {
	Text         string `json:"text"`
	Model        string `json:"model"`
	ProviderName string `json:"providerName"`
}

// audioMimeExtensions maps the accepted audio MIME types to a safe stored
// filename extension. Parameters (for example codecs=opus) are stripped before
// lookup.
var audioMimeExtensions = map[string]string{
	"audio/webm":  ".webm",
	"audio/ogg":   ".ogg",
	"audio/wav":   ".wav",
	"audio/x-wav": ".wav",
	"audio/mp4":   ".m4a",
	"audio/m4a":   ".m4a",
	"audio/mpeg":  ".mp3",
	"audio/mp3":   ".mp3",
}

var audioExtMimes = map[string]string{
	".webm": "audio/webm",
	".ogg":  "audio/ogg",
	".oga":  "audio/ogg",
	".opus": "audio/ogg",
	".wav":  "audio/wav",
	".mp4":  "audio/mp4",
	".m4a":  "audio/m4a",
	".mp3":  "audio/mpeg",
	".mpeg": "audio/mpeg",
	".mpga": "audio/mpeg",
}

// GetTranscriptionConfig returns the voice transcription configuration. When
// no provider is selected it falls back to the default enabled provider, just
// like the embedding configuration.
func (s *Service) GetTranscriptionConfig() (TranscriptionConfig, error) {
	cfg := TranscriptionConfig{}
	providerID, _ := strconv.ParseInt(s.setting(transcriptionProviderSetting, "0"), 10, 64)
	model := strings.TrimSpace(s.setting(transcriptionModelSetting, ""))
	var prov Provider
	var err error
	if providerID > 0 {
		prov, err = s.GetProvider(providerID)
		if err != nil {
			providerID = 0
		}
	}
	if providerID <= 0 {
		if p, errP := s.defaultProvider(); errP == nil {
			prov = p
			providerID = p.ID
		}
	}
	cfg.ProviderID = providerID
	if prov.ID > 0 {
		cfg.ProviderName = prov.Name
	}
	cfg.Model = model
	cfg.Configured = prov.ID > 0 && model != ""
	return cfg, nil
}

// SetTranscriptionConfig stores the provider/model used by TranscribeAudio.
// providerID 0 means "use the default enabled provider".
func (s *Service) SetTranscriptionConfig(providerID int64, model string) (TranscriptionConfig, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return TranscriptionConfig{}, errors.New("transcription model is required")
	}
	if utf8.RuneCountInString(model) > 120 {
		return TranscriptionConfig{}, errors.New("transcription model name is too long")
	}
	for _, r := range model {
		if r < 0x20 || r == 0x7f {
			return TranscriptionConfig{}, errors.New("transcription model contains invalid characters")
		}
	}
	if providerID < 0 {
		providerID = 0
	}
	if providerID > 0 {
		if _, err := s.GetProvider(providerID); err != nil {
			return TranscriptionConfig{}, err
		}
	}
	if err := s.db.SetSetting(transcriptionProviderSetting, strconv.FormatInt(providerID, 10)); err != nil {
		return TranscriptionConfig{}, err
	}
	if err := s.db.SetSetting(transcriptionModelSetting, model); err != nil {
		return TranscriptionConfig{}, err
	}
	return s.GetTranscriptionConfig()
}

// decodeAudioBase64 accepts plain base64 or a base64 data URL. It returns the
// decoded bytes and any MIME type carried by the data URL.
func decodeAudioBase64(raw string) ([]byte, string, error) {
	raw = strings.TrimSpace(raw)
	mimeFromURL := ""
	if strings.HasPrefix(strings.ToLower(raw), "data:") {
		comma := strings.Index(raw, ",")
		if comma < 0 {
			return nil, "", errors.New("audio data URL is invalid")
		}
		meta := raw[len("data:"):comma]
		lowerMeta := strings.ToLower(meta)
		if !strings.Contains(lowerMeta, ";base64") {
			return nil, "", errors.New("audio data URL must be base64 encoded")
		}
		if semi := strings.Index(meta, ";"); semi >= 0 {
			mimeFromURL = meta[:semi]
		}
		raw = raw[comma+1:]
	}
	// Reject oversized payloads before allocating the decoded buffer.
	maxEncoded := (maxTranscriptionAudioBytes/3+1)*4 + 8
	if len(raw) > maxEncoded*2+64 {
		return nil, mimeFromURL, errors.New("audio file is larger than the 25 MB limit")
	}
	encoded := raw
	if strings.ContainsAny(raw, " \n\r\t") {
		var b strings.Builder
		grow := len(raw)
		if grow > maxEncoded+1 {
			grow = maxEncoded + 1
		}
		b.Grow(grow)
		for _, r := range raw {
			switch r {
			case ' ', '\n', '\r', '\t':
				continue
			default:
				b.WriteRune(r)
				if b.Len() > maxEncoded {
					return nil, mimeFromURL, errors.New("audio file is larger than the 25 MB limit")
				}
			}
		}
		encoded = b.String()
	}
	if encoded == "" {
		return nil, mimeFromURL, errors.New("audio recording is empty")
	}
	if len(encoded) > maxEncoded {
		return nil, mimeFromURL, errors.New("audio file is larger than the 25 MB limit")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, mimeFromURL, errors.New("audio content is not valid base64")
	}
	if len(data) == 0 {
		return nil, mimeFromURL, errors.New("audio recording is empty")
	}
	if len(data) > maxTranscriptionAudioBytes {
		return nil, mimeFromURL, errors.New("audio file is larger than the 25 MB limit")
	}
	return data, mimeFromURL, nil
}

func normalizeAudioMime(raw string) string {
	mime := strings.ToLower(strings.TrimSpace(raw))
	if i := strings.Index(mime, ";"); i >= 0 {
		mime = strings.TrimSpace(mime[:i])
	}
	return mime
}

// resolveAudioMime validates the MIME type against the audio allowlist and
// derives a canonical MIME type from the filename when the caller did not
// provide one.
func resolveAudioMime(mime, fileName string) (string, error) {
	norm := normalizeAudioMime(mime)
	if _, ok := audioMimeExtensions[norm]; ok {
		return norm, nil
	}
	if norm != "" && norm != "application/octet-stream" && norm != "binary/octet-stream" {
		return "", errors.New("unsupported audio format; use webm, ogg, wav, m4a, mp4 or mp3")
	}
	ext := strings.ToLower(path.Ext(strings.ReplaceAll(strings.TrimSpace(fileName), "\\", "/")))
	if canonical, ok := audioExtMimes[ext]; ok {
		if _, allowed := audioMimeExtensions[canonical]; allowed {
			return canonical, nil
		}
	}
	return "", errors.New("unsupported audio format; use webm, ogg, wav, m4a, mp4 or mp3")
}

func audioExtForMime(mime string) string {
	if ext, ok := audioMimeExtensions[normalizeAudioMime(mime)]; ok {
		return ext
	}
	return ".webm"
}

// safeAudioFileName produces a path-free printable filename with an extension
// matching the accepted audio container.
func safeAudioFileName(fileName, mime string) string {
	raw := strings.TrimSpace(strings.ReplaceAll(fileName, "\\", "/"))
	base := path.Base(raw)
	if base == "" || base == "." || base == "/" {
		base = "audio"
	}
	ext := strings.ToLower(path.Ext(base))
	stem := strings.TrimSuffix(base, path.Ext(base))
	allowedExt := false
	switch ext {
	case ".webm", ".ogg", ".oga", ".opus", ".wav", ".mp4", ".m4a", ".mp3", ".mpeg", ".mpga":
		allowedExt = true
	}
	if !allowedExt {
		ext = audioExtForMime(mime)
	}
	var sb strings.Builder
	for _, r := range stem {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			sb.WriteRune(r)
		case r == ' ' || r == '-' || r == '_' || r == '(' || r == ')':
			sb.WriteRune(r)
		default:
			sb.WriteRune('_')
		}
	}
	stem = strings.TrimSpace(strings.Trim(sb.String(), "._-"))
	if stem == "" {
		stem = "audio"
	}
	if utf8.RuneCountInString(stem) > 80 {
		stem = string([]rune(stem)[:80])
	}
	return stem + ext
}

func redactSecret(text, secret string) string {
	if secret == "" {
		return text
	}
	return strings.ReplaceAll(text, secret, "[redacted]")
}

// TranscribeAudio decodes an audio payload (plain base64 or a data URL,
// maximum 25 MB of an allowed audio type) and posts it to the configured
// provider's OpenAI-compatible /audio/transcriptions endpoint. Audio bytes are
// never stored or logged.
func (s *Service) TranscribeAudio(ctx context.Context, audioBase64, mime, fileName string) (TranscriptionResult, error) {
	cfg, err := s.GetTranscriptionConfig()
	if err != nil {
		return TranscriptionResult{}, err
	}
	if !cfg.Configured {
		return TranscriptionResult{}, errors.New("configure a transcription provider and model in AI → Providers first")
	}

	// Validate an explicit MIME type/filename before paying for base64 decode.
	canonicalMime := ""
	if strings.TrimSpace(mime) != "" {
		canonicalMime, err = resolveAudioMime(mime, fileName)
		if err != nil {
			return TranscriptionResult{}, err
		}
	}
	data, urlMime, err := decodeAudioBase64(audioBase64)
	if err != nil {
		return TranscriptionResult{}, err
	}
	if canonicalMime == "" {
		if strings.TrimSpace(mime) == "" {
			mime = urlMime
		}
		canonicalMime, err = resolveAudioMime(mime, fileName)
		if err != nil {
			return TranscriptionResult{}, err
		}
	}
	safeName := safeAudioFileName(fileName, canonicalMime)

	prov, err := s.GetProvider(cfg.ProviderID)
	if err != nil {
		return TranscriptionResult{}, err
	}
	base, err := normalizeBaseURL(prov.BaseURL)
	if err != nil {
		return TranscriptionResult{}, err
	}
	key := s.providerKey(prov)

	var body bytes.Buffer
	body.Grow(len(data) + 512)
	mw := multipart.NewWriter(&body)
	if err := mw.WriteField("model", cfg.Model); err != nil {
		return TranscriptionResult{}, errors.New("could not prepare the transcription request")
	}
	if err := mw.WriteField("response_format", "json"); err != nil {
		return TranscriptionResult{}, errors.New("could not prepare the transcription request")
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, safeName))
	header.Set("Content-Type", canonicalMime)
	part, err := mw.CreatePart(header)
	if err != nil {
		return TranscriptionResult{}, errors.New("could not prepare the transcription request")
	}
	if _, err := part.Write(data); err != nil {
		return TranscriptionResult{}, errors.New("could not prepare the transcription request")
	}
	if err := mw.Close(); err != nil {
		return TranscriptionResult{}, errors.New("could not prepare the transcription request")
	}

	reqCtx, cancel := context.WithTimeout(ctx, transcriptionTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, base+"/audio/transcriptions", &body)
	if err != nil {
		return TranscriptionResult{}, errors.New("the transcription request could not be created")
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Accept", "application/json, text/plain")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := httpClient().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return TranscriptionResult{}, ctx.Err()
		}
		if reqCtx.Err() == context.DeadlineExceeded {
			return TranscriptionResult{}, errors.New("transcription request timed out")
		}
		return TranscriptionResult{}, errors.New(redactSecret("could not reach transcription provider: "+err.Error(), key))
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxTranscriptionResponseBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return TranscriptionResult{}, ctx.Err()
		}
		return TranscriptionResult{}, errors.New("could not read the transcription response")
	}
	if len(raw) > maxTranscriptionResponseBytes {
		return TranscriptionResult{}, errors.New("transcription response is too large")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Redact before shortening so a key that crosses the 300-character
		// truncation boundary cannot leak as a partial value.
		return TranscriptionResult{}, fmt.Errorf("transcription provider returned HTTP %d: %s",
			resp.StatusCode, shortBody([]byte(redactSecret(string(raw), key))))
	}

	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return TranscriptionResult{}, errors.New("transcription provider returned an empty response")
	}
	var text string
	if strings.HasPrefix(trimmed, "{") {
		var parsed struct {
			Text  string          `json:"text"`
			Error json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
			return TranscriptionResult{}, errors.New("transcription response is not valid JSON")
		}
		if msg := transcriptionResponseError(parsed.Error); msg != "" {
			return TranscriptionResult{}, fmt.Errorf("transcription provider error: %s",
				shortBody([]byte(redactSecret(msg, key))))
		}
		text = parsed.Text
	} else {
		text = trimmed
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return TranscriptionResult{}, errors.New("the transcription was empty; try speaking closer to the microphone")
	}
	return TranscriptionResult{Text: text, Model: cfg.Model, ProviderName: cfg.ProviderName}, nil
}

// transcriptionResponseError extracts an error message from a JSON error field
// that may be either a string or an object with a message property.
func transcriptionResponseError(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		return strings.TrimSpace(str)
	}
	var obj struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		return strings.TrimSpace(obj.Message)
	}
	return ""
}
