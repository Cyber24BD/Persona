package business

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"persona/internal/store"
)

const maxReceiptBytes = 25 * 1024 * 1024 // 25 MB per receipt

func storeLog(tx *sql.Tx, module string, id int64, kind, message string) error {
	return store.LogActivity(tx, module, id, kind, message, "user")
}

func (s *Service) logMoney(id int64, kind, message string) error {
	return store.LogActivity(s.db.DB(), "business_money", id, kind, message, "user")
}

func (s *Service) receiptDir() string {
	return filepath.Join(s.attachDir, "business")
}

func (s *Service) removeReceiptFile(stored string) {
	if stored == "" {
		return
	}
	_ = os.Remove(filepath.Join(s.receiptDir(), stored))
}

func sanitizeExt(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if len(ext) > 12 {
		return ""
	}
	for _, r := range ext {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.') {
			return ""
		}
	}
	return ext
}

func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func decodeBase64Payload(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if i := strings.Index(raw, ";base64,"); i >= 0 {
		raw = raw[i+len(";base64,"):]
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, errors.New("attachment content is not valid base64")
	}
	return data, nil
}

func isAllowedReceiptMime(mime string) bool {
	return strings.HasPrefix(mime, "image/") || mime == "application/pdf"
}

// SetMoneyEntryReceipt stores an image or PDF receipt for a money entry,
// replacing any previous receipt.
func (s *Service) SetMoneyEntryReceipt(entryID int64, fileName, mime, contentBase64 string) (MoneyEntry, error) {
	entry, err := s.GetMoneyEntry(entryID)
	if err != nil {
		return MoneyEntry{}, err
	}
	fileName = filepath.Base(strings.TrimSpace(fileName))
	if fileName == "" || fileName == "." || fileName == string(filepath.Separator) {
		fileName = "receipt"
	}
	if utf8.RuneCountInString(fileName) > 255 {
		fileName = string([]rune(fileName)[:255])
	}
	data, err := decodeBase64Payload(contentBase64)
	if err != nil {
		return MoneyEntry{}, err
	}
	if len(data) == 0 {
		return MoneyEntry{}, errors.New("attachment is empty")
	}
	if len(data) > maxReceiptBytes {
		return MoneyEntry{}, errors.New("attachment is larger than the 25 MB limit")
	}
	givenMime := strings.ToLower(strings.TrimSpace(mime))
	if i := strings.Index(givenMime, ";"); i >= 0 {
		givenMime = strings.TrimSpace(givenMime[:i])
	}
	detected := http.DetectContentType(data)
	if i := strings.Index(detected, ";"); i >= 0 {
		detected = strings.TrimSpace(detected[:i])
	}
	effectiveMime := givenMime
	if effectiveMime == "" || effectiveMime == "application/octet-stream" || !isAllowedReceiptMime(effectiveMime) {
		effectiveMime = detected
	}
	if !isAllowedReceiptMime(effectiveMime) {
		return MoneyEntry{}, errors.New("receipt must be an image or PDF")
	}
	stored, err := randomHex(16)
	if err != nil {
		return MoneyEntry{}, err
	}
	stored += sanitizeExt(fileName)
	dir := s.receiptDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return MoneyEntry{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, stored), data, 0o600); err != nil {
		return MoneyEntry{}, err
	}
	sum := sha256.Sum256(data)
	now := nowRFC()

	oldStored := ""
	if entry.ReceiptID > 0 {
		err := s.db.DB().QueryRow(
			`SELECT stored_name FROM attachments WHERE id = ? AND owner_module = 'business_money'`, entry.ReceiptID,
		).Scan(&oldStored)
		if err != nil && err != sql.ErrNoRows {
			_ = os.Remove(filepath.Join(dir, stored))
			return MoneyEntry{}, err
		}
	}

	tx, err := s.db.DB().Begin()
	if err != nil {
		_ = os.Remove(filepath.Join(dir, stored))
		return MoneyEntry{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`INSERT INTO attachments(owner_module, owner_id, file_name, stored_name, mime, size_bytes, sha256, created_at)
		 VALUES('business_money', ?, ?, ?, ?, ?, ?, ?)`,
		entryID, fileName, stored, effectiveMime, int64(len(data)), hex.EncodeToString(sum[:]), now,
	)
	if err != nil {
		_ = os.Remove(filepath.Join(dir, stored))
		return MoneyEntry{}, err
	}
	attID, err := res.LastInsertId()
	if err != nil {
		_ = os.Remove(filepath.Join(dir, stored))
		return MoneyEntry{}, err
	}
	if _, err := tx.Exec(`UPDATE money_entries SET receipt_id = ?, updated_at = ? WHERE id = ?`, attID, now, entryID); err != nil {
		_ = os.Remove(filepath.Join(dir, stored))
		return MoneyEntry{}, err
	}
	if entry.ReceiptID > 0 {
		if _, err := tx.Exec(`DELETE FROM attachments WHERE id = ? AND owner_module = 'business_money'`, entry.ReceiptID); err != nil {
			_ = os.Remove(filepath.Join(dir, stored))
			return MoneyEntry{}, err
		}
	}
	if err := storeLog(tx, "business_money", entryID, "receipt", "Receipt attached"); err != nil {
		_ = os.Remove(filepath.Join(dir, stored))
		return MoneyEntry{}, err
	}
	if err := tx.Commit(); err != nil {
		_ = os.Remove(filepath.Join(dir, stored))
		return MoneyEntry{}, err
	}
	s.removeReceiptFile(oldStored)
	return s.GetMoneyEntry(entryID)
}

func (s *Service) receiptAvailable(stored string) bool {
	if strings.TrimSpace(stored) == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(s.receiptDir(), stored))
	return err == nil && !info.IsDir()
}

// GetMoneyEntryReceipt returns the receipt bytes as base64 for preview.
func (s *Service) GetMoneyEntryReceipt(entryID int64) (ReceiptData, error) {
	entry, err := s.GetMoneyEntry(entryID)
	if err != nil {
		return ReceiptData{}, err
	}
	if entry.ReceiptID <= 0 {
		return ReceiptData{}, errors.New("entry has no receipt")
	}
	var out ReceiptData
	var stored string
	err = s.db.DB().QueryRow(
		`SELECT id, file_name, stored_name, mime FROM attachments WHERE id = ? AND owner_module = 'business_money'`, entry.ReceiptID,
	).Scan(&out.ID, &out.FileName, &stored, &out.Mime)
	if err == sql.ErrNoRows {
		return ReceiptData{}, errors.New("attachment not found")
	}
	if err != nil {
		return ReceiptData{}, err
	}
	var data []byte
	var readErr error
	if strings.TrimSpace(stored) != "" {
		data, readErr = os.ReadFile(filepath.Join(s.receiptDir(), stored))
	} else {
		readErr = os.ErrNotExist
	}
	if readErr != nil {
		if s.fetchAttachment == nil {
			return ReceiptData{}, errors.New("attachment file is missing")
		}
		if err := s.fetchAttachment(out.ID); err != nil {
			return ReceiptData{}, err
		}
		if err := s.db.DB().QueryRow(
			`SELECT stored_name FROM attachments WHERE id = ? AND owner_module = 'business_money'`, out.ID,
		).Scan(&stored); err != nil || strings.TrimSpace(stored) == "" {
			return ReceiptData{}, errors.New("attachment file is missing")
		}
		data, err = os.ReadFile(filepath.Join(s.receiptDir(), stored))
		if err != nil {
			return ReceiptData{}, errors.New("attachment file is missing")
		}
	}
	out.Base64 = base64.StdEncoding.EncodeToString(data)
	return out, nil
}

// DeleteMoneyEntryReceipt removes the receipt file of a money entry.
func (s *Service) DeleteMoneyEntryReceipt(entryID int64) (MoneyEntry, error) {
	entry, err := s.GetMoneyEntry(entryID)
	if err != nil {
		return MoneyEntry{}, err
	}
	if entry.ReceiptID <= 0 {
		return MoneyEntry{}, errors.New("entry has no receipt")
	}
	var stored string
	err = s.db.DB().QueryRow(
		`SELECT stored_name FROM attachments WHERE id = ? AND owner_module = 'business_money'`, entry.ReceiptID,
	).Scan(&stored)
	if err != nil && err != sql.ErrNoRows {
		return MoneyEntry{}, err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return MoneyEntry{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM attachments WHERE id = ? AND owner_module = 'business_money'`, entry.ReceiptID); err != nil {
		return MoneyEntry{}, err
	}
	if _, err := tx.Exec(`UPDATE money_entries SET receipt_id = 0, updated_at = ? WHERE id = ?`, nowRFC(), entryID); err != nil {
		return MoneyEntry{}, err
	}
	if err := storeLog(tx, "business_money", entryID, "receipt_removed", "Receipt removed"); err != nil {
		return MoneyEntry{}, err
	}
	if err := tx.Commit(); err != nil {
		return MoneyEntry{}, err
	}
	s.removeReceiptFile(stored)
	return s.GetMoneyEntry(entryID)
}
