package notes_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"persona/internal/modules/notes"
)

func templateByName(t *testing.T, list []notes.NoteTemplate, name string) notes.NoteTemplate {
	t.Helper()
	for _, tpl := range list {
		if tpl.Name == name {
			return tpl
		}
	}
	t.Fatalf("template %q not found in %+v", name, list)
	return notes.NoteTemplate{}
}

func TestNoteTemplates(t *testing.T) {
	e := newEnv(t)
	svc := e.svc

	list, err := svc.ListNoteTemplates()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) < 7 {
		t.Fatalf("expected built-in templates, got %d", len(list))
	}
	daily := templateByName(t, list, "Daily Journal")
	if !daily.BuiltIn || !strings.Contains(daily.BodyMD, "{{title}}") || len(daily.Tags) != 2 {
		t.Fatalf("unexpected built-in template: %+v", daily)
	}

	// Built-ins are read-only.
	if _, err := svc.SaveNoteTemplate(notes.NoteTemplateInput{ID: daily.ID, Name: "Hacked", Color: "#ffffff"}); err == nil {
		t.Fatal("expected built-in template update to fail")
	}
	if err := svc.DeleteNoteTemplate(daily.ID); err == nil {
		t.Fatal("expected built-in template delete to fail")
	}

	// Custom templates validate and dedupe tags.
	if _, err := svc.SaveNoteTemplate(notes.NoteTemplateInput{Name: "  "}); err == nil {
		t.Fatal("expected empty template name to fail")
	}
	if _, err := svc.SaveNoteTemplate(notes.NoteTemplateInput{Name: "Bad", Color: "pink"}); err == nil {
		t.Fatal("expected bad template color to fail")
	}
	if _, err := svc.SaveNoteTemplate(notes.NoteTemplateInput{Name: "Bad", Type: "weird"}); err == nil {
		t.Fatal("expected bad template type to fail")
	}
	custom, err := svc.SaveNoteTemplate(notes.NoteTemplateInput{
		Name:        "Recipe Card",
		Description: "A recipe template",
		Icon:        "chef-hat",
		Color:       "#a35f05",
		Type:        "note",
		BodyMD:      "# {{title}}\n\nMade on {{date}} ({{weekday}}) at {{time}}.\n\n## Ingredients\n- ",
		Tags:        []string{"food", " recipe ", "Food"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if custom.ID <= 0 || custom.BuiltIn || len(custom.Tags) != 2 || custom.Tags[0] != "food" || custom.Tags[1] != "recipe" {
		t.Fatalf("unexpected custom template: %+v", custom)
	}
	if _, err := svc.SaveNoteTemplate(notes.NoteTemplateInput{Name: "recipe card", Type: "note"}); err == nil {
		t.Fatal("expected duplicate template name error")
	}
	updated, err := svc.SaveNoteTemplate(notes.NoteTemplateInput{
		ID:     custom.ID,
		Name:   "Recipe Card",
		Color:  "#2856b8",
		Type:   "note",
		BodyMD: "# {{title}}\n\nUpdated {{date}}.",
		Tags:   []string{"food"},
	})
	if err != nil || updated.Color != "#2856b8" || !strings.Contains(updated.BodyMD, "Updated") {
		t.Fatalf("update failed: %+v err=%v", updated, err)
	}

	// Rendering placeholders is case-insensitive and local.
	now := time.Date(2026, 12, 23, 14, 5, 0, 0, time.Local) // Wednesday
	rendered := notes.RenderNoteTemplateText("{{TITLE}} on {{ Date }} at {{time}} / {{datetime}} / {{week_start}} / {{weekday}} / {{unknown}}", "My Note", now)
	for _, want := range []string{"My Note", "2026-12-23", "14:05", "2026-12-21", "Wednesday", "{{unknown}}"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("rendered %q missing %q", rendered, want)
		}
	}

	// Create a note from a built-in template with placeholders and extra tags.
	titleSeed := "My Day " + time.Now().Format("2006")
	created, err := svc.CreateNoteFromTemplate(notes.ApplyNoteTemplateInput{
		TemplateID: daily.ID,
		Title:      titleSeed,
		Tags:       []string{"extra"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Title != titleSeed || !strings.Contains(created.BodyMD, "# "+titleSeed) || !strings.Contains(created.BodyMD, time.Now().Format("2006-01-02")) {
		t.Fatalf("unexpected rendered note: %+v", created)
	}
	tagSet := map[string]bool{}
	for _, tag := range created.Tags {
		tagSet[tag] = true
	}
	for _, want := range []string{"journal", "daily", "extra"} {
		if !tagSet[want] {
			t.Fatalf("note tags %v missing %q", created.Tags, want)
		}
	}

	// Brainstorm template creates a brainstorm board.
	boardTpl := templateByName(t, list, "Brainstorm Board")
	board, err := svc.CreateNoteFromTemplate(notes.ApplyNoteTemplateInput{TemplateID: boardTpl.ID})
	if err != nil {
		t.Fatal(err)
	}
	if board.Type != "brainstorm" || board.Title != "Brainstorm Board" {
		t.Fatalf("unexpected brainstorm template note: %+v", board)
	}
	if _, err := svc.CreateNoteFromTemplate(notes.ApplyNoteTemplateInput{TemplateID: 99999}); err == nil {
		t.Fatal("expected missing template error")
	}
	if err := svc.DeleteNoteTemplate(custom.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteNoteTemplate(custom.ID); err == nil {
		t.Fatal("expected deleting missing template to fail")
	}
}

func TestGraphEnhancements(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	nb, err := svc.CreateNotebook(notes.NotebookInput{Name: "Work", Color: "#4f46e5"})
	if err != nil {
		t.Fatal(err)
	}
	alpha, err := svc.CreateNote(notes.NoteInput{Title: "Alpha", BodyMD: "Root note", NotebookID: nb.ID, Tags: []string{"core"}})
	if err != nil {
		t.Fatal(err)
	}
	beta, err := svc.CreateNote(notes.NoteInput{
		Title:  "Beta",
		BodyMD: "See [[Alpha|the start]] and [[Missing Note#Heading]] plus ![[photo.png]] and [[Files/Alpha.md]].",
	})
	if err != nil {
		t.Fatal(err)
	}
	gamma, err := svc.CreateNote(notes.NoteInput{Title: "Gamma", BodyMD: "Back to [[Alpha]]."})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddNoteLink(gamma.ID, "notes", alpha.ID, "ignored"); err != nil {
		t.Fatal(err)
	}

	g, err := svc.Graph()
	if err != nil {
		t.Fatal(err)
	}
	if g.Notes != 3 || g.Missing != 1 || g.UnresolvedLinks != 1 || g.EntityLinks != 1 {
		t.Fatalf("unexpected graph stats: %+v", g)
	}
	if len(g.Nodes) != 4 || len(g.Edges) != 3 || g.Links != 3 || g.Isolated != 0 || g.Backlinks != 2 {
		t.Fatalf("unexpected graph shape: nodes=%d edges=%d stats=%+v", len(g.Nodes), len(g.Edges), g)
	}
	if g.Hub.ID <= 0 || g.Hub.Degree < 2 {
		t.Fatalf("unexpected hub: %+v", g.Hub)
	}
	var missing *notes.GraphNode
	var alphaNode *notes.GraphNode
	for i := range g.Nodes {
		n := &g.Nodes[i]
		switch {
		case n.Kind == "missing":
			missing = n
		case n.ID == alpha.ID:
			alphaNode = n
		}
	}
	if missing == nil || missing.ID >= 0 || !missing.Unresolved || missing.Title != "Missing Note" || missing.Incoming != 1 || missing.Degree != 1 {
		t.Fatalf("unexpected missing ghost node: %+v", missing)
	}
	if alphaNode == nil || alphaNode.Notebook != "Work" || alphaNode.Incoming != 2 || alphaNode.Outgoing != 0 || len(alphaNode.Tags) != 1 || alphaNode.Tags[0] != "core" {
		t.Fatalf("unexpected alpha node: %+v", alphaNode)
	}
	var mixed *notes.GraphEdge
	for i := range g.Edges {
		e := &g.Edges[i]
		if e.From == gamma.ID && e.To == alpha.ID {
			mixed = e
		}
		if e.From == beta.ID && e.To == missing.ID && e.Kind != "unresolved" {
			t.Fatalf("expected unresolved edge, got %+v", e)
		}
	}
	if mixed == nil || mixed.Kind != "mixed" || mixed.Count != 2 {
		t.Fatalf("expected mixed wiki+entity edge, got %+v", mixed)
	}

	// Backlink snippets show the line containing the link.
	detail, err := svc.GetNote(alpha.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Backlinks) != 2 {
		t.Fatalf("expected 2 backlinks, got %+v", detail.Backlinks)
	}
	var betaBack *notes.Backlink
	for i := range detail.Backlinks {
		if detail.Backlinks[i].NoteID == beta.ID {
			betaBack = &detail.Backlinks[i]
		}
	}
	if betaBack == nil || betaBack.Context == "" || !strings.Contains(betaBack.Context, "[[Alpha|the start]]") {
		t.Fatalf("expected contextual backlink snippet, got %+v", detail.Backlinks)
	}

	// Creating the missing target resolves the ghost edge into a real note.
	created, err := svc.CreateNote(notes.NoteInput{Title: "Missing Note", BodyMD: "Now it exists."})
	if err != nil {
		t.Fatal(err)
	}
	g, err = svc.Graph()
	if err != nil {
		t.Fatal(err)
	}
	if g.Missing != 0 || g.UnresolvedLinks != 0 || g.Notes != 4 {
		t.Fatalf("expected unresolved link to resolve: %+v", g)
	}
	found := false
	for _, e := range g.Edges {
		if e.From == beta.ID && e.To == created.ID && e.Kind == "wiki" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected Beta->Missing Note wiki edge, got %+v", g.Edges)
	}
}

func writeVaultFileTest(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readVaultFileTest(t *testing.T, root, rel string) string {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	data, err := os.ReadFile(full)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestObsidianVaultImportAndTwoWaySync(t *testing.T) {
	e := newEnv(t)
	svc := e.svc
	vaultDir := filepath.Join(e.dir, "My Vault")
	if err := os.MkdirAll(vaultDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeVaultFileTest(t, vaultDir, "Notes/Alpha.md", "Alpha body.\n")
	writeVaultFileTest(t, vaultDir, "Daily/2026-01-01.md", "---\ntags: [daily, journal]\n---\n# Jan 1\n\nGood day [[Alpha#Section|A]].\n")
	writeVaultFileTest(t, vaultDir, "Welcome.md", "# Welcome\n\nSee [[Daily/Notes/Alpha|Alpha alias]] and [[Missing Target]].\n")
	writeVaultFileTest(t, vaultDir, ".obsidian/app.json", `{"x":1}`)
	writeVaultFileTest(t, vaultDir, ".hidden.md", "hidden")
	writeVaultFileTest(t, vaultDir, "image.png", "\x89PNG")

	// Validation.
	if _, err := svc.SaveObsidianVault(notes.ObsidianVaultInput{Path: filepath.Join(e.dir, "nope")}); err == nil {
		t.Fatal("expected missing vault folder error")
	}
	if _, err := svc.SaveObsidianVault(notes.ObsidianVaultInput{Path: "  "}); err == nil {
		t.Fatal("expected empty path error")
	}
	vault, err := svc.SaveObsidianVault(notes.ObsidianVaultInput{Path: vaultDir, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if vault.Name != "My Vault" || !vault.Enabled || vault.PushLocal {
		t.Fatalf("unexpected vault: %+v", vault)
	}
	if _, err := svc.SaveObsidianVault(notes.ObsidianVaultInput{Path: vaultDir}); err == nil {
		t.Fatal("expected duplicate vault path error")
	}

	res, err := svc.SyncObsidianVault(vault.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.TotalFiles != 3 || res.Stats.Pulled != 3 || res.Stats.Updated != 0 || res.Stats.Pushed != 0 || len(res.Stats.Errors) != 0 {
		t.Fatalf("unexpected first sync: %+v", res.Stats)
	}
	if res.Vault.LastSyncAt == "" || res.Vault.LastError != "" || res.Vault.LastStats.Pulled != 3 {
		t.Fatalf("vault stats not stored: %+v", res.Vault)
	}
	alpha, err := svc.GetNoteByTitle("Alpha")
	if err != nil {
		t.Fatal(err)
	}
	if alpha.Source != "obsidian" || !strings.HasPrefix(alpha.SourceRef, "1:") || alpha.BodyMD != "Alpha body.\n" {
		t.Fatalf("unexpected pulled note: %+v", alpha)
	}
	day, err := svc.GetNoteByTitle("2026-01-01")
	if err != nil {
		t.Fatal(err)
	}
	dayTags := strings.Join(day.Tags, ",")
	if !strings.Contains(dayTags, "daily") || !strings.Contains(dayTags, "journal") {
		t.Fatalf("expected frontmatter tags, got %v", day.Tags)
	}
	welcome, err := svc.GetNoteByTitle("Welcome")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(welcome.BodyMD, "[[Daily/Notes/Alpha|Alpha alias]]") {
		t.Fatalf("expected original Obsidian markdown preserved: %q", welcome.BodyMD)
	}
	// Obsidian-style alias/heading/path link resolves to Alpha.
	welcomeDetail, err := svc.GetNote(welcome.ID)
	if err != nil {
		t.Fatal(err)
	}
	resolvedAlpha := false
	for _, l := range welcomeDetail.Links {
		if l.Kind == "wiki" && l.ToNoteID == alpha.ID {
			resolvedAlpha = true
		}
	}
	if !resolvedAlpha {
		t.Fatalf("expected Obsidian path/alias link to resolve: %+v", welcomeDetail.Links)
	}
	// Hidden/config files were skipped.
	for _, title := range []string{"app", ".hidden", "image"} {
		if _, err := svc.GetNoteByTitle(title); err == nil {
			t.Fatalf("did not expect %q to be imported", title)
		}
	}

	// Unchanged sync is a no-op.
	res, err = svc.SyncObsidianVault(vault.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.Pulled != 0 || res.Stats.Updated != 0 || res.Stats.Pushed != 0 || res.Stats.DeletedLocal != 0 || res.Stats.DeletedRemote != 0 {
		t.Fatalf("expected clean second sync: %+v", res.Stats)
	}

	// Local edit pushes to the mapped vault file.
	alpha, _ = svc.UpdateNote(notes.NoteInput{ID: alpha.ID, Title: alpha.Title, BodyMD: "Alpha edited locally.\n", Type: "note", Tags: alpha.Tags})
	res, err = svc.SyncObsidianVault(vault.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.Pushed != 1 || res.Stats.Updated != 0 {
		t.Fatalf("expected local push: %+v", res.Stats)
	}
	if got := readVaultFileTest(t, vaultDir, "Notes/Alpha.md"); got != "Alpha edited locally.\n" {
		t.Fatalf("vault file not updated: %q", got)
	}

	// Remote edit pulls into Persona.
	writeVaultFileTest(t, vaultDir, "Daily/2026-01-01.md", "---\ntags: [daily, journal]\n---\n# Jan 1\n\nRemote edit added.\n")
	res, err = svc.SyncObsidianVault(vault.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.Updated != 1 || res.Stats.Pulled != 0 {
		t.Fatalf("expected remote pull: %+v", res.Stats)
	}
	day, _ = svc.GetNoteByTitle("2026-01-01")
	if !strings.Contains(day.BodyMD, "Remote edit added.") {
		t.Fatalf("remote edit not applied: %q", day.BodyMD)
	}

	// Local rename renames the vault file and keeps the mapping.
	alpha, _ = svc.UpdateNote(notes.NoteInput{ID: alpha.ID, Title: "Renamed Alpha", BodyMD: alpha.BodyMD, Type: "note", Tags: alpha.Tags})
	res, err = svc.SyncObsidianVault(vault.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.Pushed != 1 || res.Stats.Renamed != 1 {
		t.Fatalf("expected rename push: %+v", res.Stats)
	}
	if _, err := os.Stat(filepath.Join(vaultDir, "Notes", "Alpha.md")); !os.IsNotExist(err) {
		t.Fatalf("expected old vault file removed, err=%v", err)
	}
	if got := readVaultFileTest(t, vaultDir, "Notes/Renamed Alpha.md"); !strings.Contains(got, "Alpha edited locally") {
		t.Fatalf("renamed vault file missing content: %q", got)
	}
	res, _ = svc.SyncObsidianVault(vault.ID)
	if res.Stats.Pushed != 0 || res.Stats.Pulled != 0 || res.Stats.Updated != 0 {
		t.Fatalf("expected stable sync after rename: %+v", res.Stats)
	}

	// Push local opt-in copies unmapped Persona notes into the vault.
	local, err := svc.CreateNote(notes.NoteInput{Title: "Local Note", BodyMD: "Local content.\n"})
	if err != nil {
		t.Fatal(err)
	}
	vault, err = svc.SaveObsidianVault(notes.ObsidianVaultInput{ID: vault.ID, Name: vault.Name, Path: vaultDir, Enabled: true, PushLocal: true})
	if err != nil {
		t.Fatal(err)
	}
	res, err = svc.SyncObsidianVault(vault.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.Pushed != 1 {
		t.Fatalf("expected pushed local note: %+v", res.Stats)
	}
	if got := readVaultFileTest(t, vaultDir, "Local Note.md"); got != "Local content.\n" {
		t.Fatalf("pushed file wrong: %q", got)
	}
	localDetail, _ := svc.GetNote(local.ID)
	if localDetail.Note.Source != "obsidian" || !strings.Contains(localDetail.Note.SourceRef, "Local Note.md") {
		t.Fatalf("expected pushed note mapped: %+v", localDetail.Note)
	}

	// Deleting a mapped Persona note removes the file on the next sync.
	if err := svc.DeleteNote(local.ID); err != nil {
		t.Fatal(err)
	}
	res, err = svc.SyncObsidianVault(vault.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.DeletedRemote != 1 {
		t.Fatalf("expected remote delete propagation: %+v", res.Stats)
	}
	if _, err := os.Stat(filepath.Join(vaultDir, "Local Note.md")); !os.IsNotExist(err) {
		t.Fatalf("expected deleted note file removed, err=%v", err)
	}

	// Deleting an unchanged vault file removes the Persona note on the next sync.
	if err := os.Remove(filepath.Join(vaultDir, "Daily", "2026-01-01.md")); err != nil {
		t.Fatal(err)
	}
	res, err = svc.SyncObsidianVault(vault.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.DeletedLocal != 1 {
		t.Fatalf("expected local delete propagation: %+v", res.Stats)
	}
	if _, err := svc.GetNoteByTitle("2026-01-01"); err == nil {
		t.Fatal("expected note removed after vault file deletion")
	}

	// Conflicts: both sides changed; the newer vault file wins and is reported.
	writeVaultFileTest(t, vaultDir, "Conflict.md", "base\n")
	if _, err := svc.SyncObsidianVault(vault.ID); err != nil {
		t.Fatal(err)
	}
	conflict, err := svc.GetNoteByTitle("Conflict")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateNote(notes.NoteInput{ID: conflict.ID, Title: "Conflict", BodyMD: "local change\n", Type: "note"}); err != nil {
		t.Fatal(err)
	}
	writeVaultFileTest(t, vaultDir, "Conflict.md", "remote newer change\n")
	future := time.Now().Add(2 * time.Hour)
	if err := os.Chtimes(filepath.Join(vaultDir, "Conflict.md"), future, future); err != nil {
		t.Fatal(err)
	}
	res, err = svc.SyncObsidianVault(vault.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.Conflicts != 1 || res.Stats.Updated != 1 || len(res.Stats.ConflictNotes) != 1 || res.Stats.ConflictNotes[0] != "Conflict" {
		t.Fatalf("expected reported conflict: %+v", res.Stats)
	}
	conflict, _ = svc.GetNoteByTitle("Conflict")
	if conflict.BodyMD != "remote newer change\n" {
		t.Fatalf("expected newer remote content, got %q", conflict.BodyMD)
	}

	// Deleting the vault keeps notes and clears source mapping.
	if err := svc.DeleteObsidianVault(vault.ID); err != nil {
		t.Fatal(err)
	}
	vaults, err := svc.ListObsidianVaults()
	if err != nil || len(vaults) != 0 {
		t.Fatalf("expected no vaults after delete: %+v (%v)", vaults, err)
	}
	welcome, err = svc.GetNoteByTitle("Welcome")
	if err != nil || welcome.Source != "" || welcome.SourceRef != "" {
		t.Fatalf("notes should remain but lose source mapping: %+v err=%v", welcome, err)
	}
}
