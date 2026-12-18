package skills_test

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"persona/internal/modules"
	"persona/internal/modules/skills"
	"persona/internal/store"
)

type env struct {
	svc *skills.Service
	dir string
}

func newEnv(t *testing.T) env {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	svc := skills.NewService(st, dir)
	reg := modules.NewRegistry(skills.NewModule(svc))
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	return env{svc: svc, dir: dir}
}

func dateOffset(days int) string {
	return time.Now().AddDate(0, 0, days).Format("2006-01-02")
}

func TestSkillCRUDValidationAndTags(t *testing.T) {
	e := newEnv(t)
	svc := e.svc

	if _, err := svc.CreateSkill(skills.SkillInput{Name: "  "}); err == nil {
		t.Fatal("expected empty name to fail")
	}
	if _, err := svc.CreateSkill(skills.SkillInput{Name: "Go", Color: "purple"}); err == nil {
		t.Fatal("expected bad color to fail")
	}
	if _, err := svc.CreateSkill(skills.SkillInput{Name: "Go", Status: "expert"}); err == nil {
		t.Fatal("expected bad status to fail")
	}
	if _, err := svc.CreateSkill(skills.SkillInput{Name: "Go", Progress: 101}); err == nil {
		t.Fatal("expected progress over 100 to fail")
	}
	if _, err := svc.CreateSkill(skills.SkillInput{Name: "Go", Level: 11}); err == nil {
		t.Fatal("expected level over 10 to fail")
	}
	if _, err := svc.CreateSkill(skills.SkillInput{Name: "Go", StartDate: "2026-05-10", TargetDate: "2026-05-01"}); err == nil {
		t.Fatal("expected target before start to fail")
	}

	sk, err := svc.CreateSkill(skills.SkillInput{
		Name:          "  Go programming  ",
		DescriptionMD: "Learn Go deeply",
		Progress:      10,
		Level:         2,
		StartDate:     "2026-01-01",
		TargetDate:    "2026-12-31",
		Tags:          []string{"backend", " Backend ", "career"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if sk.Name != "Go programming" || sk.Category != "General" || sk.Color != "#6d3fc0" || sk.Icon != "graduation-cap" || sk.Status != "learning" {
		t.Fatalf("unexpected defaults: %+v", sk)
	}
	if len(sk.Tags) != 2 || sk.Tags[0] != "backend" || sk.Tags[1] != "career" {
		t.Fatalf("expected sorted unique tags, got %v", sk.Tags)
	}
	if sk.LogCount != 0 || sk.TotalMinutes != 0 || sk.LastLogDate != "" {
		t.Fatalf("unexpected derived fields: %+v", sk)
	}

	updated, err := svc.UpdateSkill(skills.SkillInput{
		ID: sk.ID, Name: "Go & SQLite", Category: "Programming", Status: "practicing",
		DescriptionMD: "Updated", Progress: 40, Level: 4, Tags: []string{"backend"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Go & SQLite" || updated.Category != "Programming" || updated.Status != "practicing" ||
		updated.Progress != 40 || updated.Level != 4 || len(updated.Tags) != 1 {
		t.Fatalf("update failed: %+v", updated)
	}

	// Filtering.
	if list, err := svc.ListSkills(skills.SkillFilter{Status: "practicing"}); err != nil || len(list) != 1 {
		t.Fatalf("status filter failed: %+v (%v)", list, err)
	}
	if list, err := svc.ListSkills(skills.SkillFilter{Status: "learning"}); err != nil || len(list) != 0 {
		t.Fatalf("expected no learning skills, got %d (%v)", len(list), err)
	}
	if list, err := svc.ListSkills(skills.SkillFilter{Category: "programming"}); err != nil || len(list) != 1 {
		t.Fatalf("category filter failed: %+v (%v)", list, err)
	}
	if list, err := svc.ListSkills(skills.SkillFilter{Search: "sqlite"}); err != nil || len(list) != 1 {
		t.Fatalf("search filter failed: %+v (%v)", list, err)
	}
	if list, err := svc.ListSkills(skills.SkillFilter{Search: "nothing"}); err != nil || len(list) != 0 {
		t.Fatalf("expected no search matches, got %d (%v)", len(list), err)
	}

	// Archive and restore keep status in sync.
	archived, err := svc.SetSkillArchived(sk.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if archived.ArchivedAt == "" || archived.Status != "archived" {
		t.Fatalf("archive failed: %+v", archived)
	}
	if list, _ := svc.ListSkills(skills.SkillFilter{}); len(list) != 0 {
		t.Fatalf("archived skill should be hidden by default, got %d", len(list))
	}
	if list, _ := svc.ListSkills(skills.SkillFilter{IncludeArchived: true}); len(list) != 1 {
		t.Fatalf("archived skill should be included, got %d", len(list))
	}
	if list, _ := svc.ListSkills(skills.SkillFilter{Status: "archived"}); len(list) != 1 {
		t.Fatalf("archived status filter should include archived skill, got %d", len(list))
	}
	restored, err := svc.SetSkillArchived(sk.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if restored.ArchivedAt != "" || restored.Status != "learning" {
		t.Fatalf("restore failed: %+v", restored)
	}

	// Editing status to archived also sets archived_at; editing back clears it.
	arch2, err := svc.UpdateSkill(skills.SkillInput{ID: sk.ID, Name: "Go & SQLite", Status: "archived", Progress: 40})
	if err != nil {
		t.Fatal(err)
	}
	if arch2.ArchivedAt == "" || arch2.Status != "archived" {
		t.Fatalf("status archived should set archived_at: %+v", arch2)
	}
	back, err := svc.UpdateSkill(skills.SkillInput{ID: sk.ID, Name: "Go & SQLite", Status: "learning", Progress: 40})
	if err != nil {
		t.Fatal(err)
	}
	if back.ArchivedAt != "" || back.Status != "learning" {
		t.Fatalf("changing status away from archived should restore: %+v", back)
	}

	// Idea conversion helper.
	id, err := svc.CreateSkillFromIdea("Public speaking", "Practice talks")
	if err != nil || id <= 0 {
		t.Fatalf("CreateSkillFromIdea failed: %d (%v)", id, err)
	}
	fromIdea, err := svc.GetSkill(id)
	if err != nil {
		t.Fatal(err)
	}
	if fromIdea.Skill.Name != "Public speaking" || fromIdea.Skill.DescriptionMD != "Practice talks" {
		t.Fatalf("unexpected idea skill: %+v", fromIdea.Skill)
	}

	if err := svc.DeleteSkill(sk.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetSkill(sk.ID); err == nil {
		t.Fatal("expected deleted skill to be gone")
	}
	if err := svc.DeleteSkill(sk.ID); err == nil {
		t.Fatal("expected deleting missing skill to fail")
	}
}

func TestProgressLogsAndDerivedCounts(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	sk, err := svc.CreateSkill(skills.SkillInput{Name: "Piano", Progress: 90})
	if err != nil {
		t.Fatal(err)
	}

	// Progress clamps to 100 and stores the effective delta.
	l1, err := svc.LogProgress(skills.SkillLogInput{SkillID: sk.ID, Date: dateOffset(-2), Minutes: 45, ProgressDelta: 20, Note: "Scales"})
	if err != nil {
		t.Fatal(err)
	}
	if l1.ProgressDelta != 10 || l1.Minutes != 45 {
		t.Fatalf("expected effective delta 10, got %+v", l1)
	}
	got, err := svc.GetSkill(sk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Skill.Progress != 100 || got.Skill.LogCount != 1 || got.Skill.TotalMinutes != 45 ||
		got.Skill.LastLogDate != dateOffset(-2) || got.Skill.LastLogMinutes != 45 {
		t.Fatalf("unexpected skill after log: %+v", got.Skill)
	}

	// Second log without progress change, today.
	l2, err := svc.LogProgress(skills.SkillLogInput{SkillID: sk.ID, Minutes: 30, ProgressDelta: -5, Note: "Review"})
	if err != nil {
		t.Fatal(err)
	}
	if l2.Date != time.Now().Format("2006-01-02") || l2.ProgressDelta != -5 {
		t.Fatalf("unexpected second log: %+v", l2)
	}
	got, _ = svc.GetSkill(sk.ID)
	if got.Skill.Progress != 95 || got.Skill.LogCount != 2 || got.Skill.TotalMinutes != 75 {
		t.Fatalf("unexpected derived stats: %+v", got.Skill)
	}
	if got.Skill.LastLogDate != l2.Date || got.Skill.LastLogMinutes != 30 {
		t.Fatalf("expected latest log to be today: %+v", got.Skill)
	}
	if len(got.Logs) != 2 || got.Logs[0].ID != l2.ID {
		t.Fatalf("expected logs newest first, got %+v", got.Logs)
	}

	if _, err := svc.LogProgress(skills.SkillLogInput{SkillID: sk.ID, Date: dateOffset(1), Minutes: 10}); err == nil {
		t.Fatal("expected future log date to fail")
	}
	if _, err := svc.LogProgress(skills.SkillLogInput{SkillID: sk.ID, Minutes: -1}); err == nil {
		t.Fatal("expected negative minutes to fail")
	}
	if _, err := svc.LogProgress(skills.SkillLogInput{SkillID: sk.ID, ProgressDelta: 101}); err == nil {
		t.Fatal("expected delta over 100 to fail")
	}
	if _, err := svc.LogProgress(skills.SkillLogInput{SkillID: 9999, Minutes: 10}); err == nil {
		t.Fatal("expected missing skill to fail")
	}

	// Deleting a log reverses its progress delta.
	if err := svc.DeleteSkillLog(l2.ID); err != nil {
		t.Fatal(err)
	}
	got, _ = svc.GetSkill(sk.ID)
	if got.Skill.Progress != 100 || got.Skill.LogCount != 1 || got.Skill.TotalMinutes != 45 {
		t.Fatalf("expected progress reversal after log delete: %+v", got.Skill)
	}
	if err := svc.DeleteSkillLog(l2.ID); err == nil {
		t.Fatal("expected deleting missing log to fail")
	}

	// Archived skills cannot be logged.
	if _, err := svc.SetSkillArchived(sk.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LogProgress(skills.SkillLogInput{SkillID: sk.ID, Minutes: 15}); err == nil {
		t.Fatal("expected logging archived skill to fail")
	}
}

func TestGoalsAndResources(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	sk, err := svc.CreateSkill(skills.SkillInput{Name: "Spanish"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.CreateGoal(skills.SkillGoalInput{SkillID: sk.ID, Title: " "}); err == nil {
		t.Fatal("expected empty goal title to fail")
	}
	if _, err := svc.CreateGoal(skills.SkillGoalInput{SkillID: sk.ID, Title: "Bad", DueDate: "tomorrow"}); err == nil {
		t.Fatal("expected bad due date to fail")
	}
	g1, err := svc.CreateGoal(skills.SkillGoalInput{SkillID: sk.ID, Title: "Learn greetings", DueDate: dateOffset(7)})
	if err != nil {
		t.Fatal(err)
	}
	g2, err := svc.CreateGoal(skills.SkillGoalInput{SkillID: sk.ID, Title: "Order food"})
	if err != nil {
		t.Fatal(err)
	}
	if g1.Position != 1 || g2.Position != 2 {
		t.Fatalf("expected sequential positions, got %d and %d", g1.Position, g2.Position)
	}
	done, err := svc.SetGoalDone(g1.ID, true)
	if err != nil || !done.Done {
		t.Fatalf("SetGoalDone failed: %+v (%v)", done, err)
	}
	updated, err := svc.UpdateGoal(skills.SkillGoalInput{ID: g2.ID, SkillID: sk.ID, Title: "Order dinner", DueDate: dateOffset(14), Position: 2})
	if err != nil || updated.Title != "Order dinner" || updated.DueDate != dateOffset(14) {
		t.Fatalf("UpdateGoal failed: %+v (%v)", updated, err)
	}
	if _, err := svc.UpdateGoal(skills.SkillGoalInput{ID: g2.ID, SkillID: 999, Title: "Mismatch"}); err == nil {
		t.Fatal("expected mismatched skill to fail")
	}

	if _, err := svc.CreateResource(skills.SkillResourceInput{SkillID: sk.ID, Title: " "}); err == nil {
		t.Fatal("expected empty resource title to fail")
	}
	if _, err := svc.CreateResource(skills.SkillResourceInput{SkillID: sk.ID, Title: "Site", Kind: "video"}); err == nil {
		t.Fatal("expected bad resource kind to fail")
	}
	if _, err := svc.CreateResource(skills.SkillResourceInput{SkillID: sk.ID, Title: "Site", Status: "started"}); err == nil {
		t.Fatal("expected bad resource status to fail")
	}
	r1, err := svc.CreateResource(skills.SkillResourceInput{SkillID: sk.ID, Title: "Duolingo", URL: "https://duolingo.com", Kind: "course", Status: "in_progress"})
	if err != nil {
		t.Fatal(err)
	}
	r2, err := svc.CreateResource(skills.SkillResourceInput{SkillID: sk.ID, Title: "Grammar book", Kind: "book"})
	if err != nil {
		t.Fatal(err)
	}
	if r2.Kind != "book" || r2.Status != "planned" {
		t.Fatalf("unexpected resource defaults: %+v", r2)
	}
	r1u, err := svc.UpdateResource(skills.SkillResourceInput{ID: r1.ID, SkillID: sk.ID, Title: "Duolingo daily", URL: "https://duolingo.com/learn", Kind: "course", Status: "done", Notes: "15 min a day"})
	if err != nil || r1u.Status != "done" || r1u.Notes != "15 min a day" {
		t.Fatalf("UpdateResource failed: %+v (%v)", r1u, err)
	}
	if err := svc.DeleteResource(r2.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteResource(r2.ID); err == nil {
		t.Fatal("expected deleting missing resource to fail")
	}
	if err := svc.DeleteGoal(g1.ID); err != nil {
		t.Fatal(err)
	}

	detail, err := svc.GetSkill(sk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Goals) != 1 || detail.Goals[0].ID != g2.ID {
		t.Fatalf("unexpected goals: %+v", detail.Goals)
	}
	if len(detail.Resources) != 1 || detail.Resources[0].ID != r1.ID {
		t.Fatalf("unexpected resources: %+v", detail.Resources)
	}
	if detail.Skill.GoalCount != 1 || detail.Skill.GoalDoneCount != 0 || detail.Skill.ResourceCount != 1 {
		t.Fatalf("unexpected counts: %+v", detail.Skill)
	}
	if len(detail.Activities) == 0 {
		t.Fatal("expected activity log entries")
	}
}

func TestCertificatesAttachmentsAndCleanup(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	sk, err := svc.CreateSkill(skills.SkillInput{Name: "Cloud"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.CreateCertificate(skills.SkillCertificateInput{SkillID: sk.ID, Title: " "}); err == nil {
		t.Fatal("expected empty certificate title to fail")
	}
	if _, err := svc.CreateCertificate(skills.SkillCertificateInput{SkillID: sk.ID, Title: "AWS", IssuedOn: "2026-02-01", ExpiresOn: "2026-01-01"}); err == nil {
		t.Fatal("expected expiry before issue to fail")
	}
	cert, err := svc.CreateCertificate(skills.SkillCertificateInput{
		SkillID: sk.ID, Title: "AWS Cloud Practitioner", Issuer: "Amazon", IssuedOn: dateOffset(-400),
		ExpiresOn: dateOffset(-1), CredentialID: "ABC-123", URL: "https://aws.example/cert",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !cert.Expired || cert.ExpiringSoon {
		t.Fatalf("expected expired certificate: %+v", cert)
	}
	soon, err := svc.CreateCertificate(skills.SkillCertificateInput{
		SkillID: sk.ID, Title: "Security", IssuedOn: dateOffset(-10), ExpiresOn: dateOffset(10),
	})
	if err != nil {
		t.Fatal(err)
	}
	if soon.Expired || !soon.ExpiringSoon {
		t.Fatalf("expected expiring-soon certificate: %+v", soon)
	}
	later, err := svc.CreateCertificate(skills.SkillCertificateInput{
		SkillID: sk.ID, Title: "Networking", IssuedOn: dateOffset(-10), ExpiresOn: dateOffset(90),
	})
	if err != nil {
		t.Fatal(err)
	}
	if later.Expired || later.ExpiringSoon {
		t.Fatalf("expected valid certificate: %+v", later)
	}

	// Text files are rejected as certificate attachments.
	txt := base64.StdEncoding.EncodeToString([]byte("hello world"))
	if _, err := svc.SetCertificateAttachment(cert.ID, "notes.txt", "text/plain", txt); err == nil {
		t.Fatal("expected non-image/PDF attachment to fail")
	}

	// A tiny PNG signature is detected as image/png.
	pngBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d}
	png64 := base64.StdEncoding.EncodeToString(pngBytes)
	withFile, err := svc.SetCertificateAttachment(cert.ID, "cert.png", "", png64)
	if err != nil {
		t.Fatal(err)
	}
	if withFile.AttachmentID <= 0 || withFile.AttachmentFileName != "cert.png" || withFile.AttachmentMime != "image/png" || withFile.AttachmentSize != int64(len(pngBytes)) {
		t.Fatalf("unexpected attachment info: %+v", withFile)
	}
	data, err := svc.GetCertificateAttachment(cert.ID)
	if err != nil {
		t.Fatal(err)
	}
	if data.FileName != "cert.png" || data.Mime != "image/png" || data.Base64 != png64 {
		t.Fatalf("unexpected attachment data: %+v", data)
	}
	files, err := os.ReadDir(filepath.Join(e.dir, "attachments", "skills"))
	if err != nil || len(files) != 1 {
		t.Fatalf("expected one stored attachment file, got %d (%v)", len(files), err)
	}
	oldStored := files[0].Name()

	// Replacing with a PDF removes the old file and row.
	pdf := []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n")
	pdf64 := base64.StdEncoding.EncodeToString(pdf)
	replaced, err := svc.SetCertificateAttachment(cert.ID, "cert.pdf", "application/pdf", "data:application/pdf;base64,"+pdf64)
	if err != nil {
		t.Fatal(err)
	}
	if replaced.AttachmentID == withFile.AttachmentID || replaced.AttachmentFileName != "cert.pdf" || replaced.AttachmentMime != "application/pdf" {
		t.Fatalf("unexpected replacement: %+v", replaced)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "attachments", "skills", oldStored)); !os.IsNotExist(err) {
		t.Fatalf("expected old attachment file to be removed, stat err=%v", err)
	}

	// Update and delete attachment separately.
	updated, err := svc.UpdateCertificate(skills.SkillCertificateInput{
		ID: cert.ID, SkillID: sk.ID, Title: "AWS Cloud Practitioner (2026)", Issuer: "Amazon Web Services",
		IssuedOn: dateOffset(-400), ExpiresOn: dateOffset(-1), CredentialID: "ABC-999", URL: "https://aws.example/cert2",
	})
	if err != nil || updated.Title != "AWS Cloud Practitioner (2026)" || updated.AttachmentID != replaced.AttachmentID {
		t.Fatalf("UpdateCertificate failed: %+v (%v)", updated, err)
	}
	cleared, err := svc.DeleteCertificateAttachment(cert.ID)
	if err != nil || cleared.AttachmentID != 0 {
		t.Fatalf("DeleteCertificateAttachment failed: %+v (%v)", cleared, err)
	}
	if _, err := svc.GetCertificateAttachment(cert.ID); err == nil {
		t.Fatal("expected missing attachment error after removal")
	}
	if files, _ := os.ReadDir(filepath.Join(e.dir, "attachments", "skills")); len(files) != 0 {
		t.Fatalf("expected attachment folder to be empty, got %d", len(files))
	}

	// Attach again, then deleting the whole skill removes cert files/rows.
	if _, err := svc.SetCertificateAttachment(soon.ID, "soon.pdf", "application/pdf", pdf64); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteCertificate(later.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteSkill(sk.ID); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(filepath.Join(e.dir, "attachments", "skills")); err != nil || len(files) != 0 {
		t.Fatalf("expected attachment files cleaned up, got %d (%v)", len(files), err)
	}
	// Accessing through the service verifies the skill is gone.
	detailErr := func() error {
		_, err := svc.GetSkill(sk.ID)
		return err
	}()
	if detailErr == nil || !strings.Contains(detailErr.Error(), "not found") {
		t.Fatalf("expected skill to be deleted, got %v", detailErr)
	}
	// Create another skill to confirm certificate table rows are gone by
	// checking that a deleted certificate cannot be updated.
	if _, err := svc.UpdateCertificate(skills.SkillCertificateInput{ID: soon.ID, Title: "Gone"}); err == nil {
		t.Fatal("expected deleted certificate to be gone")
	}
}

func TestCertificateAttachmentLazyFetchHook(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	sk, err := svc.CreateSkill(skills.SkillInput{Name: "Synced certs"})
	if err != nil {
		t.Fatal(err)
	}
	cert, err := svc.CreateCertificate(skills.SkillCertificateInput{SkillID: sk.ID, Title: "Cloud cert"})
	if err != nil {
		t.Fatal(err)
	}
	pngBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d}
	png64 := base64.StdEncoding.EncodeToString(pngBytes)
	withFile, err := svc.SetCertificateAttachment(cert.ID, "cert.png", "image/png", png64)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(e.dir, "attachments", "skills")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected one stored file, got %d (%v)", len(entries), err)
	}
	storedPath := filepath.Join(dir, entries[0].Name())
	if err := os.Remove(storedPath); err != nil {
		t.Fatal(err)
	}
	detail, err := svc.GetSkill(sk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Certificates) != 1 || !detail.Certificates[0].AttachmentPending {
		t.Fatalf("expected pending certificate attachment, got %+v", detail.Certificates)
	}
	var fetched int64
	svc.SetAttachmentFetcher(func(id int64) error {
		fetched = id
		return os.WriteFile(storedPath, pngBytes, 0o600)
	})
	data, err := svc.GetCertificateAttachment(cert.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fetched != withFile.AttachmentID || data.Base64 != png64 {
		t.Fatalf("unexpected fetch result: id=%d data=%+v", fetched, data)
	}
	detail, err = svc.GetSkill(sk.ID)
	if err != nil || detail.Certificates[0].AttachmentPending {
		t.Fatalf("expected certificate attachment loaded, got %+v (%v)", detail.Certificates, err)
	}
	if err := os.Remove(storedPath); err != nil {
		t.Fatal(err)
	}
	svc.SetAttachmentFetcher(func(id int64) error { return os.ErrNotExist })
	if _, err := svc.GetCertificateAttachment(cert.ID); err == nil {
		t.Fatal("expected fetch error to propagate")
	}
}
