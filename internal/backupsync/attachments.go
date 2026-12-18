package backupsync

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxAttachmentPlainBytes = 25 << 20 // matches the app's 25 MB upload limit

// blobStorageID scopes a content-addressed attachment blob to the current sync
// space. The provider never receives the plaintext checksum alone and blobs
// from an old Sync Key can never collide with the current space.
func blobStorageID(spaceID, sha string) string {
	return spaceID + "/" + sha
}

func attachmentOwnerSubdir(owner string) string {
	owner = strings.ToLower(strings.TrimSpace(owner))
	switch owner {
	case "notes":
		return "notes"
	case "skills":
		return "skills"
	case "business", "business_money":
		return "business"
	}
	var b strings.Builder
	for _, r := range owner {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "misc"
	}
	return b.String()
}

func sanitizeAttachmentExt(name string) string {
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

func (e *engine) attachmentPath(owner, stored string) string {
	stored = strings.TrimSpace(stored)
	if stored == "" || stored == "." || stored == ".." {
		return ""
	}
	stored = filepath.Base(stored)
	if stored == "." || stored == ".." || stored == string(filepath.Separator) {
		return ""
	}
	return filepath.Join(e.attachDir, attachmentOwnerSubdir(owner), stored)
}

func (e *engine) attachmentLocalExists(owner, stored string) bool {
	path := e.attachmentPath(owner, stored)
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func (e *engine) removeAttachmentFile(owner, stored string) {
	path := e.attachmentPath(owner, stored)
	if path != "" {
		_ = os.Remove(path)
	}
}

func (e *engine) syncAttachmentRow(attachmentID int64) error {
	if attachmentID <= 0 || !e.tables["attachments"] {
		return nil
	}
	var owner, stored, sha string
	err := e.db.DB().QueryRow(`SELECT owner_module, stored_name, sha256 FROM attachments WHERE id = ?`, attachmentID).Scan(&owner, &stored, &sha)
	if err == sql.ErrNoRows {
		_, err2 := e.db.DB().Exec(`DELETE FROM sync_attachments WHERE attachment_id = ?`, attachmentID)
		return err2
	}
	if err != nil {
		return err
	}
	m, ok, err := getMappingByLocalID(e.db.DB(), "attachments", attachmentID)
	if err != nil {
		return err
	}
	if !ok {
		// Ensure the row has an identity before recording attachment state.
		if _, err := e.ensureLocalUID("attachments", attachmentID); err != nil {
			return err
		}
		m, ok, err = getMappingByLocalID(e.db.DB(), "attachments", attachmentID)
		if err != nil || !ok {
			return err
		}
	}
	uid := m.UID
	sha = strings.ToLower(strings.TrimSpace(sha))
	status := "pending"
	if e.attachmentLocalExists(owner, stored) {
		status = "available"
	}
	// Keep an already-confirmed upload status when the same checksum is still
	// present locally.
	var oldSHA, oldStatus string
	if err := e.db.DB().QueryRow(`SELECT sha256, status FROM sync_attachments WHERE attachment_id = ?`, attachmentID).Scan(&oldSHA, &oldStatus); err == nil {
		if oldStatus == "uploaded" && oldSHA == sha && e.attachmentLocalExists(owner, stored) {
			status = "uploaded"
		}
	}
	if _, err := e.db.DB().Exec(`DELETE FROM sync_attachments WHERE uid = ? AND attachment_id <> ?`, uid, attachmentID); err != nil {
		return err
	}
	_, err = e.db.DB().Exec(`INSERT INTO sync_attachments(attachment_id, uid, sha256, status, updated_at)
		VALUES(?, ?, ?, ?, ?)
		ON CONFLICT(attachment_id) DO UPDATE SET
			uid = excluded.uid, sha256 = excluded.sha256, status = excluded.status, updated_at = excluded.updated_at`,
		attachmentID, uid, sha, status, e.nowRFC())
	return err
}

func (e *engine) refreshAttachmentSync() error {
	if !e.tables["attachments"] {
		return nil
	}
	rows, err := e.db.DB().Query(`SELECT id FROM attachments ORDER BY id`)
	if err != nil {
		return err
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, id := range ids {
		if err := e.syncAttachmentRow(id); err != nil {
			return err
		}
	}
	_, err = e.db.DB().Exec(`DELETE FROM sync_attachments WHERE attachment_id NOT IN (SELECT id FROM attachments)`)
	return err
}

func (e *engine) countPendingAttachments() int {
	var n int
	err := e.db.DB().QueryRow(`SELECT COUNT(*) FROM sync_attachments WHERE status = 'pending'`).Scan(&n)
	if err != nil {
		return 0
	}
	return n
}

func (e *engine) markAttachmentUploaded(attachmentID int64, sha string) error {
	_, err := e.db.DB().Exec(`UPDATE sync_attachments SET status = 'uploaded', sha256 = ?, updated_at = ? WHERE attachment_id = ?`,
		sha, e.nowRFC(), attachmentID)
	return err
}

// uploadBlobs encrypts and uploads local attachment files to the provider.
// Blobs are content-addressed by the plaintext SHA-256 and encrypted with the
// user's Sync Key, so the provider never sees file contents.
func (e *engine) uploadBlobs(ctx context.Context) error {
	if !e.tables["attachments"] {
		return nil
	}
	rows, err := e.db.DB().Query(`SELECT id, owner_module, stored_name, sha256 FROM attachments WHERE stored_name <> '' ORDER BY id`)
	if err != nil {
		return err
	}
	type item struct {
		id     int64
		owner  string
		stored string
		sha    string
	}
	items := []item{}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.owner, &it.stored, &it.sha); err != nil {
			rows.Close()
			return err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	seen := map[string]bool{}
	for _, it := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		path := e.attachmentPath(it.owner, it.stored)
		if path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		if len(data) > maxAttachmentPlainBytes {
			return fmt.Errorf("attachment %q is larger than the 25 MB sync limit", filepath.Base(it.stored))
		}
		computed := sha256Hex(data)
		sha := strings.ToLower(strings.TrimSpace(it.sha))
		if !validSHA(sha) {
			sha = computed
			if _, err := e.db.DB().Exec(`UPDATE attachments SET sha256 = ? WHERE id = ?`, sha, it.id); err != nil {
				return err
			}
			if err := e.syncAttachmentRow(it.id); err != nil {
				return err
			}
		} else if computed != sha {
			return errors.New("an attachment file does not match its stored checksum")
		}
		var status string
		if err := e.db.DB().QueryRow(`SELECT status FROM sync_attachments WHERE attachment_id = ? AND sha256 = ?`, it.id, sha).Scan(&status); err == nil && status == "uploaded" {
			continue
		}
		if uploaded, ok := seen[sha]; ok {
			if uploaded {
				if err := e.markAttachmentUploaded(it.id, sha); err != nil {
					return err
				}
			}
			continue
		}
		has, err := e.remote.HasBlob(ctx, blobStorageID(e.spaceID, sha))
		if err != nil {
			return err
		}
		if !has {
			enc, err := encryptBlob(e.encKey, e.spaceID, sha, data)
			if err != nil {
				return err
			}
			if err := e.remote.PutBlob(ctx, blobStorageID(e.spaceID, sha), enc); err != nil {
				return err
			}
			e.summary.BlobsUploaded++
		}
		seen[sha] = true
		if err := e.markAttachmentUploaded(it.id, sha); err != nil {
			return err
		}
	}
	return nil
}

// fetchAttachment downloads and decrypts one pending attachment blob into the
// local attachments folder.
func (e *engine) fetchAttachment(ctx context.Context, attachmentID int64) error {
	if attachmentID <= 0 || !e.tables["attachments"] {
		return errors.New("attachment not found")
	}
	var fileName, owner, stored, tableSHA string
	err := e.db.DB().QueryRow(`SELECT file_name, owner_module, stored_name, sha256 FROM attachments WHERE id = ?`, attachmentID).
		Scan(&fileName, &owner, &stored, &tableSHA)
	if err == sql.ErrNoRows {
		return errors.New("attachment not found")
	}
	if err != nil {
		return err
	}
	if e.attachmentLocalExists(owner, stored) {
		return nil
	}
	sha := ""
	_ = e.db.DB().QueryRow(`SELECT sha256 FROM sync_attachments WHERE attachment_id = ?`, attachmentID).Scan(&sha)
	sha = strings.ToLower(strings.TrimSpace(sha))
	if !validSHA(sha) {
		sha = strings.ToLower(strings.TrimSpace(tableSHA))
	}
	if !validSHA(sha) {
		return errors.New("attachment is ready to sync, but it has no checksum yet")
	}
	enc, err := e.remote.GetBlob(ctx, blobStorageID(e.spaceID, sha))
	if err != nil {
		return fmt.Errorf("attachment is ready to sync, but the file is not available yet: %w", err)
	}
	plain, err := decryptBlob(e.encKey, e.spaceID, sha, enc)
	if err != nil {
		return fmt.Errorf("could not decrypt attachment: %w", err)
	}
	if len(plain) > maxAttachmentPlainBytes {
		return errors.New("attachment is larger than the allowed limit")
	}
	if sha256Hex(plain) != sha {
		return errors.New("downloaded attachment is damaged (checksum mismatch)")
	}
	storedNew, err := randomUID()
	if err != nil {
		return err
	}
	storedNew += sanitizeAttachmentExt(fileName)
	dir := filepath.Join(e.attachDir, attachmentOwnerSubdir(owner))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".sync-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(plain); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		// Chmod is best effort on platforms that support it.
		_ = err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	dest := filepath.Join(dir, storedNew)
	if err := os.Rename(tmpName, dest); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if _, err := e.db.DB().Exec(`UPDATE attachments SET stored_name = ? WHERE id = ?`, storedNew, attachmentID); err != nil {
		_ = os.Remove(dest)
		return err
	}
	_, _ = e.db.DB().Exec(`UPDATE sync_attachments SET status = 'uploaded', sha256 = ?, updated_at = ? WHERE attachment_id = ?`,
		sha, e.nowRFC(), attachmentID)
	e.summary.BlobsDownloaded++
	return nil
}

func (e *engine) pendingAttachmentIDs() ([]int64, error) {
	rows, err := e.db.DB().Query(`SELECT attachment_id FROM sync_attachments WHERE status = 'pending' ORDER BY attachment_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (e *engine) fetchAllPending(ctx context.Context) (Summary, error) {
	var firstErr error
	failed := 0
	ids, err := e.pendingAttachmentIDs()
	if err != nil {
		return e.summary, err
	}
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return e.summary, err
		}
		if err := e.fetchAttachment(ctx, id); err != nil {
			failed++
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		e.markTouched("core", id)
	}
	if err := e.refreshAttachmentSync(); err != nil {
		return e.summary, err
	}
	e.summary.PendingAttachments = e.countPendingAttachments()
	if failed > 0 {
		if firstErr == nil {
			firstErr = fmt.Errorf("%d attachment(s) could not be downloaded", failed)
		} else {
			firstErr = fmt.Errorf("%d attachment(s) could not be downloaded: %w", failed, firstErr)
		}
	}
	return e.summary, firstErr
}

func (e *engine) pendingAttachments() ([]PendingAttachment, error) {
	rows, err := e.db.DB().Query(`SELECT a.id, sa.uid, a.file_name, a.mime, a.size_bytes, a.owner_module,
			COALESCE(NULLIF(sa.sha256, ''), a.sha256), sa.status, a.created_at
		FROM attachments a JOIN sync_attachments sa ON sa.attachment_id = a.id
		WHERE sa.status = 'pending' ORDER BY a.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PendingAttachment{}
	for rows.Next() {
		var p PendingAttachment
		if err := rows.Scan(&p.ID, &p.UID, &p.FileName, &p.Mime, &p.SizeBytes, &p.OwnerModule, &p.SHA256, &p.Status, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ensure time import is used for helper timestamps.
var _ = time.RFC3339
