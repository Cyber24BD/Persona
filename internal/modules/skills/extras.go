package skills

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"persona/internal/store"
)

const maxCertificateBytes = 25 * 1024 * 1024 // 25 MB per file

// --- Skill detail ---

// GetSkill returns one skill with logs, goals, resources, certificates and
// recent activity.
func (s *Service) GetSkill(id int64) (SkillDetail, error) {
	sk, err := s.getSkill(id)
	if err != nil {
		return SkillDetail{}, err
	}
	logs, err := s.listLogs(id)
	if err != nil {
		return SkillDetail{}, err
	}
	goals, err := s.listGoals(id)
	if err != nil {
		return SkillDetail{}, err
	}
	resources, err := s.listResources(id)
	if err != nil {
		return SkillDetail{}, err
	}
	certs, err := s.listCertificates(id)
	if err != nil {
		return SkillDetail{}, err
	}
	acts, err := s.db.ListActivity("skills", id, 30)
	if err != nil {
		return SkillDetail{}, err
	}
	return SkillDetail{
		Skill:        sk,
		Logs:         logs,
		Goals:        goals,
		Resources:    resources,
		Certificates: certs,
		Activities:   acts,
	}, nil
}

// CreateSkillFromIdea creates a skill from a brainstorm idea card.
func (s *Service) CreateSkillFromIdea(name, description string) (int64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Untitled skill"
	}
	if utf8.RuneCountInString(name) > maxNameLen {
		name = strings.TrimSpace(string([]rune(name)[:maxNameLen]))
	}
	sk, err := s.CreateSkill(SkillInput{
		Name:          name,
		Category:      defaultCategory,
		DescriptionMD: strings.TrimSpace(description),
	})
	if err != nil {
		return 0, err
	}
	return sk.ID, nil
}

// --- Resources ---

const resourceSelect = `SELECT id, skill_id, title, url, kind, status, notes, created_at, updated_at FROM skill_resources`

func scanResource(sc rowScanner) (SkillResource, error) {
	var r SkillResource
	err := sc.Scan(&r.ID, &r.SkillID, &r.Title, &r.URL, &r.Kind, &r.Status, &r.Notes, &r.CreatedAt, &r.UpdatedAt)
	return r, err
}

func (s *Service) getResource(id int64) (SkillResource, error) {
	if id <= 0 {
		return SkillResource{}, errors.New("resource not found")
	}
	r, err := scanResource(s.db.DB().QueryRow(resourceSelect+` WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return SkillResource{}, errors.New("resource not found")
	}
	return r, err
}

func (s *Service) listResources(skillID int64) ([]SkillResource, error) {
	rows, err := s.db.DB().Query(resourceSelect+` WHERE skill_id = ? ORDER BY id`, skillID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SkillResource{}
	for rows.Next() {
		r, err := scanResource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func normalizeResourceInput(in SkillResourceInput) (SkillResourceInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return in, errors.New("resource title is required")
	}
	if utf8.RuneCountInString(in.Title) > maxGoalTitleLen {
		return in, errors.New("resource title is too long")
	}
	in.URL = strings.TrimSpace(in.URL)
	if len(in.URL) > maxURLLen {
		return in, errors.New("url is too long")
	}
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	if in.Kind == "" {
		in.Kind = "link"
	}
	switch in.Kind {
	case "link", "book", "course", "doc":
	default:
		return in, errors.New("resource kind must be link, book, course or doc")
	}
	in.Status = strings.ToLower(strings.TrimSpace(in.Status))
	if in.Status == "" {
		in.Status = "planned"
	}
	switch in.Status {
	case "planned", "in_progress", "done":
	default:
		return in, errors.New("resource status must be planned, in_progress or done")
	}
	in.Notes = strings.TrimSpace(in.Notes)
	if utf8.RuneCountInString(in.Notes) > maxResourceNote {
		return in, errors.New("resource notes are too long")
	}
	return in, nil
}

// CreateResource adds a learning resource to a skill.
func (s *Service) CreateResource(in SkillResourceInput) (SkillResource, error) {
	if err := s.skillExists(in.SkillID); err != nil {
		return SkillResource{}, err
	}
	in, err := normalizeResourceInput(in)
	if err != nil {
		return SkillResource{}, err
	}
	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO skill_resources(skill_id, title, url, kind, status, notes, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		in.SkillID, in.Title, in.URL, in.Kind, in.Status, in.Notes, now, now,
	)
	if err != nil {
		return SkillResource{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return SkillResource{}, err
	}
	_ = store.LogActivity(s.db.DB(), "skills", in.SkillID, "resource_added", "Resource added", "user")
	return s.getResource(id)
}

// UpdateResource updates a learning resource.
func (s *Service) UpdateResource(in SkillResourceInput) (SkillResource, error) {
	existing, err := s.getResource(in.ID)
	if err != nil {
		return SkillResource{}, err
	}
	if in.SkillID > 0 && in.SkillID != existing.SkillID {
		return SkillResource{}, errors.New("resource does not belong to that skill")
	}
	in.SkillID = existing.SkillID
	in, err = normalizeResourceInput(in)
	if err != nil {
		return SkillResource{}, err
	}
	if _, err := s.db.DB().Exec(
		`UPDATE skill_resources SET title = ?, url = ?, kind = ?, status = ?, notes = ?, updated_at = ? WHERE id = ?`,
		in.Title, in.URL, in.Kind, in.Status, in.Notes, nowRFC(), in.ID,
	); err != nil {
		return SkillResource{}, err
	}
	return s.getResource(in.ID)
}

// DeleteResource removes a learning resource.
func (s *Service) DeleteResource(id int64) error {
	r, err := s.getResource(id)
	if err != nil {
		return err
	}
	if _, err := s.db.DB().Exec(`DELETE FROM skill_resources WHERE id = ?`, id); err != nil {
		return err
	}
	_ = store.LogActivity(s.db.DB(), "skills", r.SkillID, "resource_deleted", "Resource removed", "user")
	return nil
}

// --- Certificates ---

const certificateSelect = `SELECT c.id, c.skill_id, c.title, c.issuer, c.issued_on, c.expires_on,
	c.credential_id, c.url, c.attachment_id, c.created_at, c.updated_at,
	COALESCE(a.file_name, ''), COALESCE(a.mime, ''), COALESCE(a.size_bytes, 0), COALESCE(a.stored_name, '')
	FROM skill_certificates c
	LEFT JOIN attachments a ON a.id = c.attachment_id AND a.owner_module = 'skills'`

func applyCertificateExpiry(c *SkillCertificate) {
	c.Expired = false
	c.ExpiringSoon = false
	if c.ExpiresOn == "" {
		return
	}
	today := todayLocal()
	if c.ExpiresOn < today {
		c.Expired = true
		return
	}
	limit := time.Now().AddDate(0, 0, 30).Format(dateLayout)
	if c.ExpiresOn <= limit {
		c.ExpiringSoon = true
	}
}

func (s *Service) scanCertificate(sc rowScanner) (SkillCertificate, error) {
	var c SkillCertificate
	var stored string
	err := sc.Scan(
		&c.ID, &c.SkillID, &c.Title, &c.Issuer, &c.IssuedOn, &c.ExpiresOn,
		&c.CredentialID, &c.URL, &c.AttachmentID, &c.CreatedAt, &c.UpdatedAt,
		&c.AttachmentFileName, &c.AttachmentMime, &c.AttachmentSize, &stored,
	)
	if err == nil {
		applyCertificateExpiry(&c)
		if c.AttachmentID > 0 {
			available := false
			if strings.TrimSpace(stored) != "" {
				if info, statErr := os.Stat(filepath.Join(s.attachmentSkillDir(), stored)); statErr == nil && !info.IsDir() {
					available = true
				}
			}
			c.AttachmentPending = !available
		}
	}
	return c, err
}

func (s *Service) getCertificate(id int64) (SkillCertificate, error) {
	if id <= 0 {
		return SkillCertificate{}, errors.New("certificate not found")
	}
	c, err := s.scanCertificate(s.db.DB().QueryRow(certificateSelect+` WHERE c.id = ?`, id))
	if err == sql.ErrNoRows {
		return SkillCertificate{}, errors.New("certificate not found")
	}
	return c, err
}

func (s *Service) listCertificates(skillID int64) ([]SkillCertificate, error) {
	rows, err := s.db.DB().Query(certificateSelect+` WHERE c.skill_id = ? ORDER BY c.id DESC`, skillID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SkillCertificate{}
	for rows.Next() {
		c, err := s.scanCertificate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func normalizeCertificateInput(in SkillCertificateInput) (SkillCertificateInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return in, errors.New("certificate title is required")
	}
	if utf8.RuneCountInString(in.Title) > maxGoalTitleLen {
		return in, errors.New("certificate title is too long")
	}
	in.Issuer = strings.TrimSpace(in.Issuer)
	if utf8.RuneCountInString(in.Issuer) > maxNameLen {
		return in, errors.New("issuer is too long")
	}
	issued, err := normDate(in.IssuedOn)
	if err != nil {
		return in, fmt.Errorf("issue date: %w", err)
	}
	in.IssuedOn = issued
	expires, err := normDate(in.ExpiresOn)
	if err != nil {
		return in, fmt.Errorf("expiry date: %w", err)
	}
	in.ExpiresOn = expires
	if in.IssuedOn != "" && in.ExpiresOn != "" && in.ExpiresOn < in.IssuedOn {
		return in, errors.New("expiry date cannot be before issue date")
	}
	in.CredentialID = strings.TrimSpace(in.CredentialID)
	if utf8.RuneCountInString(in.CredentialID) > 200 {
		return in, errors.New("credential ID is too long")
	}
	in.URL = strings.TrimSpace(in.URL)
	if len(in.URL) > maxURLLen {
		return in, errors.New("url is too long")
	}
	return in, nil
}

// CreateCertificate adds a certificate to a skill.
func (s *Service) CreateCertificate(in SkillCertificateInput) (SkillCertificate, error) {
	if err := s.skillExists(in.SkillID); err != nil {
		return SkillCertificate{}, err
	}
	in, err := normalizeCertificateInput(in)
	if err != nil {
		return SkillCertificate{}, err
	}
	now := nowRFC()
	res, err := s.db.DB().Exec(
		`INSERT INTO skill_certificates(skill_id, title, issuer, issued_on, expires_on, credential_id, url, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.SkillID, in.Title, in.Issuer, in.IssuedOn, in.ExpiresOn, in.CredentialID, in.URL, now, now,
	)
	if err != nil {
		return SkillCertificate{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return SkillCertificate{}, err
	}
	_ = store.LogActivity(s.db.DB(), "skills", in.SkillID, "certificate_added", "Certificate added", "user")
	return s.getCertificate(id)
}

// UpdateCertificate updates certificate metadata. The attachment is managed
// separately through SetCertificateAttachment and DeleteCertificateAttachment.
func (s *Service) UpdateCertificate(in SkillCertificateInput) (SkillCertificate, error) {
	existing, err := s.getCertificate(in.ID)
	if err != nil {
		return SkillCertificate{}, err
	}
	if in.SkillID > 0 && in.SkillID != existing.SkillID {
		return SkillCertificate{}, errors.New("certificate does not belong to that skill")
	}
	in.SkillID = existing.SkillID
	in, err = normalizeCertificateInput(in)
	if err != nil {
		return SkillCertificate{}, err
	}
	if _, err := s.db.DB().Exec(
		`UPDATE skill_certificates SET title = ?, issuer = ?, issued_on = ?, expires_on = ?,
		 credential_id = ?, url = ?, updated_at = ? WHERE id = ?`,
		in.Title, in.Issuer, in.IssuedOn, in.ExpiresOn, in.CredentialID, in.URL, nowRFC(), in.ID,
	); err != nil {
		return SkillCertificate{}, err
	}
	return s.getCertificate(in.ID)
}

func (s *Service) attachmentSkillDir() string {
	return filepath.Join(s.attachDir, "skills")
}

func (s *Service) removeAttachmentFile(stored string) {
	if stored == "" {
		return
	}
	_ = os.Remove(filepath.Join(s.attachmentSkillDir(), stored))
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

// DeleteCertificate removes a certificate and its attachment, if any.
func (s *Service) DeleteCertificate(id int64) error {
	c, err := s.getCertificate(id)
	if err != nil {
		return err
	}
	var stored string
	if c.AttachmentID > 0 {
		err := s.db.DB().QueryRow(
			`SELECT stored_name FROM attachments WHERE id = ? AND owner_module = 'skills'`, c.AttachmentID,
		).Scan(&stored)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM attachments WHERE owner_module = 'skills' AND owner_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM skill_certificates WHERE id = ?`, id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.removeAttachmentFile(stored)
	_ = store.LogActivity(s.db.DB(), "skills", c.SkillID, "certificate_deleted", "Certificate removed", "user")
	return nil
}

// SetCertificateAttachment stores an image or PDF file for a certificate,
// replacing any previous attachment.
func (s *Service) SetCertificateAttachment(certID int64, fileName, mime, contentBase64 string) (SkillCertificate, error) {
	cert, err := s.getCertificate(certID)
	if err != nil {
		return SkillCertificate{}, err
	}
	fileName = filepath.Base(strings.TrimSpace(fileName))
	if fileName == "" || fileName == "." || fileName == string(filepath.Separator) {
		fileName = "certificate"
	}
	if utf8.RuneCountInString(fileName) > 255 {
		fileName = string([]rune(fileName)[:255])
	}
	data, err := decodeBase64Payload(contentBase64)
	if err != nil {
		return SkillCertificate{}, err
	}
	if len(data) == 0 {
		return SkillCertificate{}, errors.New("attachment is empty")
	}
	if len(data) > maxCertificateBytes {
		return SkillCertificate{}, errors.New("attachment is larger than the 25 MB limit")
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
	if effectiveMime == "" || effectiveMime == "application/octet-stream" || !isAllowedCertMime(effectiveMime) {
		effectiveMime = detected
	}
	if !isAllowedCertMime(effectiveMime) {
		return SkillCertificate{}, errors.New("certificate attachment must be an image or PDF")
	}
	stored, err := randomHex(16)
	if err != nil {
		return SkillCertificate{}, err
	}
	stored += sanitizeExt(fileName)
	dir := s.attachmentSkillDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return SkillCertificate{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, stored), data, 0o600); err != nil {
		return SkillCertificate{}, err
	}
	sum := sha256.Sum256(data)
	now := nowRFC()

	oldStored := ""
	if cert.AttachmentID > 0 {
		err := s.db.DB().QueryRow(
			`SELECT stored_name FROM attachments WHERE id = ? AND owner_module = 'skills'`, cert.AttachmentID,
		).Scan(&oldStored)
		if err != nil && err != sql.ErrNoRows {
			_ = os.Remove(filepath.Join(dir, stored))
			return SkillCertificate{}, err
		}
	}

	tx, err := s.db.DB().Begin()
	if err != nil {
		_ = os.Remove(filepath.Join(dir, stored))
		return SkillCertificate{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`INSERT INTO attachments(owner_module, owner_id, file_name, stored_name, mime, size_bytes, sha256, created_at)
		 VALUES('skills', ?, ?, ?, ?, ?, ?, ?)`,
		certID, fileName, stored, effectiveMime, int64(len(data)), hex.EncodeToString(sum[:]), now,
	)
	if err != nil {
		_ = os.Remove(filepath.Join(dir, stored))
		return SkillCertificate{}, err
	}
	attID, err := res.LastInsertId()
	if err != nil {
		_ = os.Remove(filepath.Join(dir, stored))
		return SkillCertificate{}, err
	}
	if _, err := tx.Exec(`UPDATE skill_certificates SET attachment_id = ?, updated_at = ? WHERE id = ?`, attID, now, certID); err != nil {
		_ = os.Remove(filepath.Join(dir, stored))
		return SkillCertificate{}, err
	}
	if cert.AttachmentID > 0 {
		if _, err := tx.Exec(`DELETE FROM attachments WHERE id = ? AND owner_module = 'skills'`, cert.AttachmentID); err != nil {
			_ = os.Remove(filepath.Join(dir, stored))
			return SkillCertificate{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		_ = os.Remove(filepath.Join(dir, stored))
		return SkillCertificate{}, err
	}
	s.removeAttachmentFile(oldStored)
	_ = store.LogActivity(s.db.DB(), "skills", cert.SkillID, "certificate_file", "Certificate attachment saved", "user")
	return s.getCertificate(certID)
}

func isAllowedCertMime(mime string) bool {
	return strings.HasPrefix(mime, "image/") || mime == "application/pdf"
}

// GetCertificateAttachment returns the certificate attachment bytes as base64
// for preview.
func (s *Service) GetCertificateAttachment(certID int64) (CertificateAttachmentData, error) {
	cert, err := s.getCertificate(certID)
	if err != nil {
		return CertificateAttachmentData{}, err
	}
	if cert.AttachmentID <= 0 {
		return CertificateAttachmentData{}, errors.New("certificate has no attachment")
	}
	var out CertificateAttachmentData
	var stored string
	err = s.db.DB().QueryRow(
		`SELECT id, file_name, stored_name, mime FROM attachments WHERE id = ? AND owner_module = 'skills'`, cert.AttachmentID,
	).Scan(&out.ID, &out.FileName, &stored, &out.Mime)
	if err == sql.ErrNoRows {
		return CertificateAttachmentData{}, errors.New("attachment not found")
	}
	if err != nil {
		return CertificateAttachmentData{}, err
	}
	var data []byte
	var readErr error
	if strings.TrimSpace(stored) != "" {
		data, readErr = os.ReadFile(filepath.Join(s.attachmentSkillDir(), stored))
	} else {
		readErr = os.ErrNotExist
	}
	if readErr != nil {
		if s.fetchAttachment == nil {
			return CertificateAttachmentData{}, errors.New("attachment file is missing")
		}
		if err := s.fetchAttachment(out.ID); err != nil {
			return CertificateAttachmentData{}, err
		}
		if err := s.db.DB().QueryRow(
			`SELECT stored_name FROM attachments WHERE id = ? AND owner_module = 'skills'`, out.ID,
		).Scan(&stored); err != nil || strings.TrimSpace(stored) == "" {
			return CertificateAttachmentData{}, errors.New("attachment file is missing")
		}
		data, err = os.ReadFile(filepath.Join(s.attachmentSkillDir(), stored))
		if err != nil {
			return CertificateAttachmentData{}, errors.New("attachment file is missing")
		}
	}
	out.Base64 = base64.StdEncoding.EncodeToString(data)
	return out, nil
}

// DeleteCertificateAttachment removes the certificate's attachment file.
func (s *Service) DeleteCertificateAttachment(certID int64) (SkillCertificate, error) {
	cert, err := s.getCertificate(certID)
	if err != nil {
		return SkillCertificate{}, err
	}
	if cert.AttachmentID <= 0 {
		return SkillCertificate{}, errors.New("certificate has no attachment")
	}
	var stored string
	err = s.db.DB().QueryRow(
		`SELECT stored_name FROM attachments WHERE id = ? AND owner_module = 'skills'`, cert.AttachmentID,
	).Scan(&stored)
	if err != nil && err != sql.ErrNoRows {
		return SkillCertificate{}, err
	}
	tx, err := s.db.DB().Begin()
	if err != nil {
		return SkillCertificate{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM attachments WHERE id = ? AND owner_module = 'skills'`, cert.AttachmentID); err != nil {
		return SkillCertificate{}, err
	}
	if _, err := tx.Exec(`UPDATE skill_certificates SET attachment_id = 0, updated_at = ? WHERE id = ?`, nowRFC(), certID); err != nil {
		return SkillCertificate{}, err
	}
	if err := tx.Commit(); err != nil {
		return SkillCertificate{}, err
	}
	s.removeAttachmentFile(stored)
	_ = store.LogActivity(s.db.DB(), "skills", cert.SkillID, "certificate_file_removed", "Certificate attachment removed", "user")
	return s.getCertificate(certID)
}
