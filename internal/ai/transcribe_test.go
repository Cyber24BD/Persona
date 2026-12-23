package ai

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTranscriptionProvider(t *testing.T, svc *Service, baseURL, apiKey string) Provider {
	t.Helper()
	p, err := svc.CreateProvider(ProviderInput{
		Name:    "Mock Speech",
		BaseURL: baseURL,
		APIKey:  apiKey,
		Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTranscribeAudioRedactsKeyBeforeTruncation(t *testing.T) {
	const secret = "sk-boundary-secret-0123456789abcdef"
	// Put the key across the 300-character short-body boundary: shortBody first
	// would keep a prefix of the key and miss the full-string replacement.
	prefix := strings.Repeat("x", 290)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(prefix + secret + " tail"))
	}))
	defer server.Close()
	jsonServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{"message": prefix + secret + " tail"},
		})
	}))
	defer jsonServer.Close()
	stringErrServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": "invalid credentials " + secret,
		})
	}))
	defer stringErrServer.Close()

	svc := newMemoryService(t)
	b64 := base64.StdEncoding.EncodeToString([]byte("audio"))
	for _, tc := range []struct {
		name      string
		url       string
		wantError string
	}{
		{"http error body", server.URL + "/v1", "HTTP 400"},
		{"json error object", jsonServer.URL + "/v1", "transcription provider error"},
		{"json error string", stringErrServer.URL + "/v1", "transcription provider error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newTranscriptionProvider(t, svc, tc.url, secret)
			if _, err := svc.SetTranscriptionConfig(p.ID, "whisper-1"); err != nil {
				t.Fatal(err)
			}
			_, err := svc.TranscribeAudio(context.Background(), b64, "audio/webm", "a.webm")
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("err = %v, want containing %q", err, tc.wantError)
			}
			if strings.Contains(err.Error(), secret[:12]) {
				t.Fatalf("partial API key leaked: %v", err)
			}
		})
	}
}

func TestTranscriptionConfigDefaultsAndValidation(t *testing.T) {
	svc := newMemoryService(t)
	cfg, err := svc.GetTranscriptionConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Configured || cfg.ProviderID != 0 || cfg.Model != "" {
		t.Fatalf("expected empty config, got %+v", cfg)
	}
	if _, err := svc.SetTranscriptionConfig(0, "   "); err == nil {
		t.Fatal("expected missing model error")
	}
	if _, err := svc.SetTranscriptionConfig(0, strings.Repeat("m", 121)); err == nil {
		t.Fatal("expected long model error")
	}
	if _, err := svc.SetTranscriptionConfig(0, "whisper\nmodel"); err == nil {
		t.Fatal("expected control character model error")
	}
	if _, err := svc.SetTranscriptionConfig(9999, "whisper-1"); err == nil {
		t.Fatal("expected unknown provider error")
	}

	p := newTranscriptionProvider(t, svc, "http://127.0.0.1:1/v1", "sk-config-key")
	cfg, err = svc.SetTranscriptionConfig(0, " whisper-1 ")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Configured || cfg.ProviderID != p.ID || cfg.ProviderName != p.Name || cfg.Model != "whisper-1" {
		t.Fatalf("cfg = %+v", cfg)
	}
	if raw, ok, _ := svc.db.GetSetting(transcriptionModelSetting); !ok || raw != "whisper-1" {
		t.Fatalf("stored model setting = %q (%v)", raw, ok)
	}
	if raw, ok, _ := svc.db.GetSetting(transcriptionProviderSetting); !ok || raw != "0" {
		t.Fatalf("stored provider setting = %q (%v)", raw, ok)
	}

	cfg, err = svc.SetTranscriptionConfig(p.ID, "gpt-4o-transcribe")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Configured || cfg.ProviderID != p.ID || cfg.Model != "gpt-4o-transcribe" {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestTranscribeAudioMultipartAuthAndJSON(t *testing.T) {
	audio := []byte("fake-webm-audio-bytes")
	audioB64 := base64.StdEncoding.EncodeToString(audio)
	secret := "sk-super-secret-transcription-key"

	var gotModel, gotFormat, gotAuth, gotPath, gotMethod, gotFileMime, gotFileName string
	var gotBytes []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			t.Errorf("parse multipart: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		gotModel = r.FormValue("model")
		gotFormat = r.FormValue("response_format")
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Errorf("form file: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer file.Close()
		gotFileName = header.Filename
		gotFileMime = header.Header.Get("Content-Type")
		gotBytes, _ = io.ReadAll(file)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"text":"  hello from voice  "}`))
	}))
	defer server.Close()

	svc := newMemoryService(t)
	p := newTranscriptionProvider(t, svc, server.URL+"/v1", secret)
	if _, err := svc.SetTranscriptionConfig(p.ID, "whisper-1"); err != nil {
		t.Fatal(err)
	}
	res, err := svc.TranscribeAudio(context.Background(), audioB64, "audio/webm;codecs=opus", "voice recording.webm")
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "hello from voice" || res.Model != "whisper-1" || res.ProviderName != "Mock Speech" {
		t.Fatalf("result = %+v", res)
	}
	if gotMethod != http.MethodPost || gotPath != "/v1/audio/transcriptions" {
		t.Fatalf("request = %s %s", gotMethod, gotPath)
	}
	if gotAuth != "Bearer "+secret {
		t.Fatalf("auth = %q", gotAuth)
	}
	if gotModel != "whisper-1" || gotFormat != "json" {
		t.Fatalf("model=%q format=%q", gotModel, gotFormat)
	}
	if gotFileMime != "audio/webm" || gotFileName != "voice recording.webm" {
		t.Fatalf("file name=%q mime=%q", gotFileName, gotFileMime)
	}
	if string(gotBytes) != string(audio) {
		t.Fatalf("audio bytes mismatch")
	}

	// Data URL provides the MIME type when none is passed, and the filename
	// receives an extension matching the canonical audio type.
	var secondName, secondMime string
	server2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			t.Errorf("parse multipart 2: %v", err)
			return
		}
		_, header, err := r.FormFile("file")
		if err != nil {
			t.Errorf("form file 2: %v", err)
			return
		}
		secondName = header.Filename
		secondMime = header.Header.Get("Content-Type")
		_, _ = w.Write([]byte("plain text transcript"))
	}))
	defer server2.Close()
	p2 := newTranscriptionProvider(t, svc, server2.URL+"/v1", "")
	// providerID 0 falls back to the first enabled provider (p), so select p2 explicitly.
	if _, err := svc.SetTranscriptionConfig(p2.ID, "whisper-1"); err != nil {
		t.Fatal(err)
	}
	dataURL := "data:audio/ogg;base64," + base64.StdEncoding.EncodeToString([]byte("ogg-bytes"))
	res, err = svc.TranscribeAudio(context.Background(), dataURL, "", "memo")
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "plain text transcript" {
		t.Fatalf("plain text result = %+v", res)
	}
	if secondMime != "audio/ogg" || secondName != "memo.ogg" {
		t.Fatalf("second name=%q mime=%q", secondName, secondMime)
	}
}

func TestTranscribeAudioPlainTextFallbackAndDefaultProvider(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.Header.Get("Authorization"), "Bearer sk-default") {
			t.Errorf("unexpected auth %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("\n  plain line one\nline two  \n"))
	}))
	defer server.Close()
	svc := newMemoryService(t)
	newTranscriptionProvider(t, svc, server.URL+"/v1", "sk-default")
	// providerID 0 = default enabled provider.
	if _, err := svc.SetTranscriptionConfig(0, "whisper-1"); err != nil {
		t.Fatal(err)
	}
	res, err := svc.TranscribeAudio(context.Background(), base64.StdEncoding.EncodeToString([]byte("x")), "audio/mpeg", "clip.mp3")
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "plain line one\nline two" || res.Model != "whisper-1" {
		t.Fatalf("result = %+v", res)
	}
}

func TestTranscribeAudioValidation(t *testing.T) {
	svc := newMemoryService(t)
	// Not configured yet.
	if _, err := svc.TranscribeAudio(context.Background(), "AAAA", "audio/webm", "a.webm"); err == nil || !strings.Contains(err.Error(), "configure") {
		t.Fatalf("expected not-configured error, got %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("server should not be called for invalid input")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	p := newTranscriptionProvider(t, svc, server.URL+"/v1", "sk-test")
	if _, err := svc.SetTranscriptionConfig(p.ID, "whisper-1"); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		b64  string
		mime string
		file string
		part string
	}{
		{"empty", "", "audio/webm", "a.webm", "empty"},
		{"whitespace", "   \n", "audio/webm", "a.webm", "empty"},
		{"invalid base64", "!!!not base64!!!", "audio/webm", "a.webm", "base64"},
		{"text mime", base64.StdEncoding.EncodeToString([]byte("x")), "text/plain", "a.webm", "unsupported audio"},
		{"image mime", base64.StdEncoding.EncodeToString([]byte("x")), "image/png", "a.png", "unsupported audio"},
		{"unknown filename", base64.StdEncoding.EncodeToString([]byte("x")), "", "notes.txt", "unsupported audio"},
		{"oversized", strings.Repeat("A", (maxTranscriptionAudioBytes/3+1)*4+64), "audio/webm", "big.webm", "25 MB"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.TranscribeAudio(context.Background(), tc.b64, tc.mime, tc.file)
			if err == nil || !strings.Contains(err.Error(), tc.part) {
				t.Fatalf("err = %v, want contains %q", err, tc.part)
			}
		})
	}
}

func TestTranscribeAudioHTTPErrorRedactionAndCancellation(t *testing.T) {
	const secret = "sk-key-that-must-not-leak"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("mode") {
		case "slow":
			select {
			case <-r.Context().Done():
			case <-time.After(400 * time.Millisecond):
			}
			return
		default:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("invalid api key " + secret + " in request"))
		}
	}))
	defer server.Close()
	svc := newMemoryService(t)
	p := newTranscriptionProvider(t, svc, server.URL+"/v1", secret)
	if _, err := svc.SetTranscriptionConfig(p.ID, "whisper-1"); err != nil {
		t.Fatal(err)
	}
	b64 := base64.StdEncoding.EncodeToString([]byte("audio"))
	_, err := svc.TranscribeAudio(context.Background(), b64, "audio/webm", "a.webm")
	if err == nil || !strings.Contains(err.Error(), "HTTP 401") {
		t.Fatalf("expected HTTP 401 error, got %v", err)
	}
	if strings.Contains(err.Error(), secret) || !strings.Contains(err.Error(), "[redacted]") {
		t.Fatalf("API key leaked or not redacted: %v", err)
	}

	// JSON error envelope on a 200 response is also redacted.
	jsonErrServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{"message": "bad credentials " + secret},
		})
	}))
	defer jsonErrServer.Close()
	pJSON := newTranscriptionProvider(t, svc, jsonErrServer.URL+"/v1", secret)
	if _, err := svc.SetTranscriptionConfig(pJSON.ID, "whisper-1"); err != nil {
		t.Fatal(err)
	}
	_, err = svc.TranscribeAudio(context.Background(), b64, "audio/webm", "a.webm")
	if err == nil || !strings.Contains(err.Error(), "transcription provider error") {
		t.Fatalf("expected JSON provider error, got %v", err)
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("API key leaked: %v", err)
	}

	// Context cancellation aborts the request.
	slowServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(400 * time.Millisecond):
		}
	}))
	defer slowServer.Close()
	pSlow := newTranscriptionProvider(t, svc, slowServer.URL+"/v1", secret)
	if _, err := svc.SetTranscriptionConfig(pSlow.ID, "whisper-1"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	_, err = svc.TranscribeAudio(ctx, b64, "audio/webm", "a.webm")
	if err == nil || (!errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled)) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
}

func TestTranscribeAudioOversizedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("a", maxTranscriptionResponseBytes+10)))
	}))
	defer server.Close()
	svc := newMemoryService(t)
	p := newTranscriptionProvider(t, svc, server.URL+"/v1", "sk-test")
	if _, err := svc.SetTranscriptionConfig(p.ID, "whisper-1"); err != nil {
		t.Fatal(err)
	}
	_, err := svc.TranscribeAudio(context.Background(), base64.StdEncoding.EncodeToString([]byte("audio")), "audio/webm", "a.webm")
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("expected response size error, got %v", err)
	}
}
