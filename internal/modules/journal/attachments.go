package journal

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxAttachmentBytes = 25 * 1024 * 1024 // 25 MB per audio memo
	attachmentOwner    = "journal"
	attachmentDirName  = "journal"
)

var journalAudioMimeExtensions = map[string]string{
	"audio/webm":  ".webm",
	"audio/ogg":   ".ogg",
	"audio/wav":   ".wav",
	"audio/x-wav": ".wav",
	"audio/mp4":   ".m4a",
	"audio/m4a":   ".m4a",
	"audio/mpeg":  ".mp3",
	"audio/mp3":   ".mp3",
}

var journalAudioExtMimes = map[string]string{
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

// SetDataDir sets Persona's data folder; journal audio memos are stored under
// <dataDir>/attachments/journal. It must be called during wiring before
// attachments are used.
func (s *Service) SetDataDir(dir string) { s.dataDir = strings.TrimSpace(dir) }

// SetAttachmentFetcher wires Cloud Sync so synced attachment placeholders can
// be downloaded on demand before playback.
func (s *Service) SetAttachmentFetcher(fn func(int64) error) { s.fetchAttachment = fn }

func (s *Service) attachmentDir() (string, error) {
	if strings.TrimSpace(s.dataDir) == "" {
		return "", errors.New("journal audio memos are not available: data directory is not set")
	}
	return filepath.Join(s.dataDir, "attachments", attachmentDirName), nil
}

func (s *Service) optionalAttachmentDir() string {
	dir, err := s.attachmentDir()
	if err != nil {
		return ""
	}
	return dir
}

func journalNormalizeMime(raw string) string {
	mime := strings.ToLower(strings.TrimSpace(raw))
	if i := strings.Index(mime, ";"); i >= 0 {
		mime = strings.TrimSpace(mime[:i])
	}
	return mime
}

func journalResolveAudioMime(mime, fileName string) (string, error) {
	norm := journalNormalizeMime(mime)
	if _, ok := journalAudioMimeExtensions[norm]; ok {
		return norm, nil
	}
	if norm != "" && norm != "application/octet-stream" && norm != "binary/octet-stream" {
		return "", errors.New("only audio recordings can be attached (webm, ogg, wav, m4a, mp4 or mp3)")
	}
	ext := strings.ToLower(path.Ext(strings.ReplaceAll(strings.TrimSpace(fileName), "\\", "/")))
	if canonical, ok := journalAudioExtMimes[ext]; ok {
		if _, allowed := journalAudioMimeExtensions[canonical]; allowed {
			return canonical, nil
		}
	}
	return "", errors.New("only audio recordings can be attached (webm, ogg, wav, m4a, mp4 or mp3)")
}

func journalAudioExt(mime string) string {
	if ext, ok := journalAudioMimeExtensions[journalNormalizeMime(mime)]; ok {
		return ext
	}
	return ".webm"
}

func journalDecodeBase64(raw string) ([]byte, string, error) {
	raw = strings.TrimSpace(raw)
	mimeFromURL := ""
	if strings.HasPrefix(strings.ToLower(raw), "data:") {
		comma := strings.Index(raw, ",")
		if comma < 0 {
			return nil, "", errors.New("attachment data URL is invalid")
		}
		meta := raw[len("data:"):comma]
		if !strings.Contains(strings.ToLower(meta), ";base64") {
			return nil, "", errors.New("attachment data URL must be base64 encoded")
		}
		if semi := strings.Index(meta, ";"); semi >= 0 {
			mimeFromURL = meta[:semi]
		}
		raw = raw[comma+1:]
	}
	maxEncoded := (maxAttachmentBytes/3+1)*4 + 8
	if len(raw) > maxEncoded*2+64 {
		// Even generously whitespace-formatted base64 for a 25 MB payload fits
		// well under this; reject before scanning/copying a giant string.
		return nil, mimeFromURL, errors.New("attachment is larger than the 25 MB limit")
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
					return nil, mimeFromURL, errors.New("attachment is larger than the 25 MB limit")
				}
			}
		}
		encoded = b.String()
	}
	if encoded == "" {
		return nil, mimeFromURL, errors.New("attachment is empty")
	}
	if len(encoded) > maxEncoded {
		return nil, mimeFromURL, errors.New("attachment is larger than the 25 MB limit")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, mimeFromURL, errors.New("attachment content is not valid base64")
	}
	if len(data) == 0 {
		return nil, mimeFromURL, errors.New("attachment is empty")
	}
	if len(data) > maxAttachmentBytes {
		return nil, mimeFromURL, errors.New("attachment is larger than the 25 MB limit")
	}
	return data, mimeFromURL, nil
}

func journalRandomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func journalSafeFileName(raw, mime string) string {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	base := path.Base(s)
	if base == "" || base == "." || base == "/" {
		base = "audio memo"
	}
	var sb strings.Builder
	for _, r := range base {
		if r < 0x20 || r == 0x7f {
			continue
		}
		sb.WriteRune(r)
	}
	base = strings.TrimSpace(sb.String())
	if base == "" || base == "." || base == ".." || base == "/" {
		base = "audio memo"
	}
	ext := strings.ToLower(path.Ext(base))
	allowedExt := false
	switch ext {
	case ".webm", ".ogg", ".oga", ".opus", ".wav", ".mp4", ".m4a", ".mp3", ".mpeg", ".mpga":
		allowedExt = true
	}
	if !allowedExt {
		base = strings.TrimSpace(strings.TrimSuffix(base, path.Ext(base)))
		if base == "" {
			base = "audio memo"
		}
		base += journalAudioExt(mime)
	}
	runes := []rune(base)
	if len(runes) > 255 {
		base = string(runes[:255])
	}
	return base
}

func (s *Service) entryExists(entryID int64) error {
	if entryID <= 0 {
		return ErrNotFound
	}
	var id int64
	err := s.db.DB().QueryRow(`SELECT id FROM journal_entries WHERE id = ?`, entryID).Scan(&id)
	if err == sql.ErrNoRows {
		return ErrNotFound
	}
	return err
}

func attachmentPending(dir, stored string) bool {
	if dir == "" || strings.TrimSpace(stored) == "" {
		return true
	}
	info, err := os.Stat(filepath.Join(dir, filepath.Base(stored)))
	return err != nil || info.IsDir()
}

// listAttachmentsForEntry reads memo metadata for one entry. When dir is empty
// (storage not configured) rows are still listed and flagged pending.
func (s *Service) listAttachmentsForEntry(entryID int64, dir string) ([]Attachment, error) {
	rows, err := s.db.DB().Query(
		`SELECT id, owner_id, file_name, stored_name, mime, size_bytes, created_at FROM attachments
		 WHERE owner_module = ? AND owner_id = ? ORDER BY id`, attachmentOwner, entryID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Attachment{}
	for rows.Next() {
		var a Attachment
		var stored string
		if err := rows.Scan(&a.ID, &a.EntryID, &a.FileName, &stored, &a.Mime, &a.SizeBytes, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.Pending = attachmentPending(dir, stored)
		out = append(out, a)
	}
	return out, rows.Err()
}

// attachmentsForEntries groups memo metadata for the requested entry ids by
// entry id. Only those rows are read and stat'ed, so a page of recent entries
// does not touch every audio memo in the database.
func (s *Service) attachmentsForEntries(dir string, entryIDs []int64) (map[int64][]Attachment, error) {
	out := map[int64][]Attachment{}
	if len(entryIDs) == 0 {
		return out, nil
	}
	const chunkSize = 400
	for start := 0; start < len(entryIDs); start += chunkSize {
		end := start + chunkSize
		if end > len(entryIDs) {
			end = len(entryIDs)
		}
		chunk := entryIDs[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
		args := make([]any, 0, len(chunk)+1)
		args = append(args, attachmentOwner)
		for _, id := range chunk {
			args = append(args, id)
		}
		rows, err := s.db.DB().Query(
			`SELECT id, owner_id, file_name, stored_name, mime, size_bytes, created_at FROM attachments
			 WHERE owner_module = ? AND owner_id IN (`+placeholders+`) ORDER BY owner_id, id`,
			args...,
		)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var a Attachment
			var stored string
			if err := rows.Scan(&a.ID, &a.EntryID, &a.FileName, &stored, &a.Mime, &a.SizeBytes, &a.CreatedAt); err != nil {
				_ = rows.Close()
				return nil, err
			}
			a.Pending = attachmentPending(dir, stored)
			out[a.EntryID] = append(out[a.EntryID], a)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		_ = rows.Close()
	}
	return out, nil
}

func (s *Service) fillAttachments(e *Entry) error {
	if e.ID <= 0 {
		e.Attachments = []Attachment{}
		return nil
	}
	atts, err := s.listAttachmentsForEntry(e.ID, s.optionalAttachmentDir())
	if err != nil {
		return err
	}
	if atts == nil {
		atts = []Attachment{}
	}
	e.Attachments = atts
	return nil
}

// AddAttachment stores an audio memo under <dataDir>/attachments/journal and
// links it to a journal entry. contentBase64 may be plain base64 or a data URL.
func (s *Service) AddAttachment(entryID int64, fileName, mime, contentBase64 string) (Attachment, error) {
	dir, err := s.attachmentDir()
	if err != nil {
		return Attachment{}, err
	}
	if err := s.entryExists(entryID); err != nil {
		return Attachment{}, err
	}
	data, urlMime, err := journalDecodeBase64(contentBase64)
	if err != nil {
		return Attachment{}, err
	}
	if strings.TrimSpace(mime) == "" {
		mime = urlMime
	}
	if strings.TrimSpace(mime) == "" {
		// Prefer a sniffed type only when it is an accepted audio MIME; webm
		// sniffing can yield video/webm, so filename extensions still win.
		if detected := http.DetectContentType(data); detected != "" {
			if _, ok := journalAudioMimeExtensions[journalNormalizeMime(detected)]; ok {
				mime = detected
			}
		}
	}
	canonicalMime, err := journalResolveAudioMime(mime, fileName)
	if err != nil {
		return Attachment{}, err
	}
	safeName := journalSafeFileName(fileName, canonicalMime)
	stored, err := journalRandomHex(16)
	if err != nil {
		return Attachment{}, err
	}
	stored += journalAudioExt(canonicalMime)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Attachment{}, err
	}
	fullPath := filepath.Join(dir, stored)
	if err := os.WriteFile(fullPath, data, 0o600); err != nil {
		return Attachment{}, err
	}
	sum := sha256.Sum256(data)
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.DB().Exec(
		`INSERT INTO attachments(owner_module, owner_id, file_name, stored_name, mime, size_bytes, sha256, created_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		attachmentOwner, entryID, safeName, stored, canonicalMime, int64(len(data)), hex.EncodeToString(sum[:]), now,
	)
	if err != nil {
		_ = os.Remove(fullPath)
		return Attachment{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		_ = os.Remove(fullPath)
		return Attachment{}, err
	}
	return Attachment{
		ID:        id,
		EntryID:   entryID,
		FileName:  safeName,
		Mime:      canonicalMime,
		SizeBytes: int64(len(data)),
		CreatedAt: now,
	}, nil
}

// ListAttachments returns the audio memos attached to one entry.
func (s *Service) ListAttachments(entryID int64) ([]Attachment, error) {
	dir, err := s.attachmentDir()
	if err != nil {
		return nil, err
	}
	if err := s.entryExists(entryID); err != nil {
		return nil, err
	}
	return s.listAttachmentsForEntry(entryID, dir)
}

// GetAttachmentData returns an audio memo as base64 for playback. When the
// local file is missing it asks the Cloud Sync fetch hook to download it.
func (s *Service) GetAttachmentData(id int64) (AttachmentData, error) {
	dir, err := s.attachmentDir()
	if err != nil {
		return AttachmentData{}, err
	}
	if id <= 0 {
		return AttachmentData{}, errors.New("attachment not found")
	}
	var out AttachmentData
	var stored string
	err = s.db.DB().QueryRow(
		`SELECT id, owner_id, file_name, stored_name, mime FROM attachments WHERE id = ? AND owner_module = ?`,
		id, attachmentOwner,
	).Scan(&out.ID, &out.EntryID, &out.FileName, &stored, &out.Mime)
	if err == sql.ErrNoRows {
		return AttachmentData{}, errors.New("attachment not found")
	}
	if err != nil {
		return AttachmentData{}, err
	}
	readStored := func(name string) ([]byte, error) {
		if strings.TrimSpace(name) == "" {
			return nil, os.ErrNotExist
		}
		return readStoredAudioFile(filepath.Join(dir, filepath.Base(name)))
	}
	data, readErr := readStored(stored)
	if readErr != nil {
		if errors.Is(readErr, errAttachmentTooLarge) {
			return AttachmentData{}, readErr
		}
		if s.fetchAttachment == nil {
			return AttachmentData{}, errors.New("attachment file is missing")
		}
		if err := s.fetchAttachment(id); err != nil {
			return AttachmentData{}, err
		}
		if err := s.db.DB().QueryRow(
			`SELECT stored_name FROM attachments WHERE id = ? AND owner_module = ?`, id, attachmentOwner,
		).Scan(&stored); err != nil || strings.TrimSpace(stored) == "" {
			return AttachmentData{}, errors.New("attachment file is missing")
		}
		data, readErr = readStored(stored)
		if readErr != nil {
			if errors.Is(readErr, errAttachmentTooLarge) {
				return AttachmentData{}, readErr
			}
			return AttachmentData{}, errors.New("attachment file is missing")
		}
	}
	out.Base64 = base64.StdEncoding.EncodeToString(data)
	return out, nil
}

var errAttachmentTooLarge = errors.New("attachment is larger than the 25 MB limit")

// readStoredAudioFile reads a stored memo with a hard size cap so a tampered
// or externally placed file cannot allocate unbounded memory during playback.
func readStoredAudioFile(fullPath string) ([]byte, error) {
	f, err := os.Open(fullPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, statErr := f.Stat(); statErr == nil && info.IsDir() {
		return nil, os.ErrNotExist
	} else if statErr == nil && info.Size() > maxAttachmentBytes {
		return nil, errAttachmentTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(f, maxAttachmentBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxAttachmentBytes {
		return nil, errAttachmentTooLarge
	}
	return data, nil
}

// DeleteAttachment removes an attachment row and its stored file.
func (s *Service) DeleteAttachment(id int64) error {
	dir, err := s.attachmentDir()
	if err != nil {
		return err
	}
	if id <= 0 {
		return errors.New("attachment not found")
	}
	var stored string
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	err = tx.QueryRow(
		`SELECT stored_name FROM attachments WHERE id = ? AND owner_module = ?`, id, attachmentOwner,
	).Scan(&stored)
	if err == sql.ErrNoRows {
		return errors.New("attachment not found")
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM attachments WHERE id = ? AND owner_module = ?`, id, attachmentOwner); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if strings.TrimSpace(stored) != "" {
		_ = os.Remove(filepath.Join(dir, filepath.Base(stored)))
	}
	return nil
}

// attachmentFilesForEntry returns stored file paths to remove when an entry is
// deleted. Callers remove them after the deleting transaction commits.
func (s *Service) attachmentFilesForEntryTx(tx *sql.Tx, entryID int64) ([]string, error) {
	rows, err := tx.Query(
		`SELECT stored_name FROM attachments WHERE owner_module = ? AND owner_id = ?`, attachmentOwner, entryID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	dir := s.optionalAttachmentDir()
	files := []string{}
	for rows.Next() {
		var stored string
		if err := rows.Scan(&stored); err != nil {
			return nil, err
		}
		if dir != "" && strings.TrimSpace(stored) != "" {
			files = append(files, filepath.Join(dir, filepath.Base(stored)))
		}
	}
	return files, rows.Err()
}
