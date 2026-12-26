package bookmarks

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxImportBytes = 10 << 20 // 10 MB text cap

var importTokenRe = regexp.MustCompile(`(?is)<h3[^>]*>(.*?)</h3>|<a\s+([^>]*)>(.*?)</a>|<dl\b[^>]*>|</dl\s*>`)

type importItem struct {
	URL          string
	Title        string
	Description  string
	NotesMD      string
	SiteName     string
	Author       string
	ContentType  string
	Status       string
	Source       string
	Collection   string
	CollectionID int64
	Tags         []string
	Favorite     bool
	Highlights   []HighlightInput
}

type importJSONBookmark struct {
	URL          string   `json:"url"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	NotesMD      string   `json:"notesMd"`
	SiteName     string   `json:"siteName"`
	Author       string   `json:"author"`
	ContentType  string   `json:"contentType"`
	Status       string   `json:"status"`
	Source       string   `json:"source"`
	Collection   string   `json:"collection"`
	CollectionID int64    `json:"collectionId"`
	Tags         []string `json:"tags"`
	Favorite     bool     `json:"favorite"`
	Highlights   []struct {
		Quote    string `json:"quote"`
		Note     string `json:"note"`
		Color    string `json:"color"`
		Position int    `json:"position"`
	} `json:"highlights"`
}

type importJSONArchive struct {
	Collections []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Color       string `json:"color"`
		Icon        string `json:"icon"`
	} `json:"collections"`
	Bookmarks []importJSONBookmark `json:"bookmarks"`
}

type exportBookmark struct {
	Bookmark
	Highlights []Highlight `json:"highlights"`
}

type exportArchive struct {
	Version     int              `json:"version"`
	ExportedAt  string           `json:"exportedAt"`
	Collections []Collection     `json:"collections"`
	Bookmarks   []exportBookmark `json:"bookmarks"`
}

func (s *Service) collectionByName(name string) (int64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, nil
	}
	var id int64
	err := s.db.DB().QueryRow(`SELECT id FROM bookmark_collections WHERE name = ? COLLATE NOCASE`, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return 0, err
}

func (s *Service) ensureImportCollection(name string, cache map[string]int64) (int64, bool, error) {
	name = strings.TrimSpace(name)
	if name == "" || isGenericImportFolder(name) {
		return 0, false, nil
	}
	if utf8.RuneCountInString(name) > maxCollectionName {
		name = truncateRunes(name, maxCollectionName)
	}
	key := strings.ToLower(name)
	if id, ok := cache[key]; ok {
		return id, false, nil
	}
	if id, err := s.collectionByName(name); err != nil {
		return 0, false, err
	} else if id > 0 {
		cache[key] = id
		return id, false, nil
	}
	c, err := s.CreateCollection(CollectionInput{Name: name})
	if err != nil {
		if existingID, findErr := s.collectionByName(name); findErr == nil && existingID > 0 {
			cache[key] = existingID
			return existingID, false, nil
		}
		return 0, false, err
	}
	cache[key] = c.ID
	return c.ID, true, nil
}

func isGenericImportFolder(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "bookmarks", "bookmarks bar", "bookmarks toolbar", "bookmarks menu", "favorites", "favorites bar", "other bookmarks":
		return true
	}
	return false
}

func (s *Service) importOne(item importItem, defaultCollectionID int64, cache map[string]int64, res *ImportResult) (int64, error) {
	collectionID := item.CollectionID
	if item.Collection != "" {
		if id, created, err := s.ensureImportCollection(item.Collection, cache); err == nil && id > 0 {
			collectionID = id
			if created {
				res.CollectionsCreated++
			}
		}
	}
	if collectionID <= 0 {
		collectionID = defaultCollectionID
	}
	source := item.Source
	if source == "" {
		source = "import"
	}
	in := BookmarkInput{
		URL: item.URL, Title: item.Title, Description: item.Description, NotesMD: item.NotesMD,
		SiteName: item.SiteName, Author: item.Author, ContentType: item.ContentType,
		CollectionID: collectionID, Favorite: item.Favorite, Status: item.Status, Source: source, Tags: item.Tags,
	}
	b, err := s.CreateBookmark(in)
	if err != nil {
		if errors.Is(err, ErrDuplicate) {
			res.Duplicates++
			return 0, nil
		}
		res.Skipped++
		if len(res.Errors) < 20 {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", truncateRunes(item.URL, 80), err))
		}
		return 0, nil
	}
	for _, h := range item.Highlights {
		if strings.TrimSpace(h.Quote) == "" {
			continue
		}
		h.BookmarkID = b.ID
		if _, err := s.AddHighlight(h); err != nil {
			res.Skipped++
			if len(res.Errors) < 20 {
				res.Errors = append(res.Errors, fmt.Sprintf("highlight on %s: %v", truncateRunes(b.URL, 80), err))
			}
		} else {
			res.HighlightsImported++
		}
	}
	res.Imported++
	return b.ID, nil
}

// ImportBookmarks imports Netscape HTML, JSON archive, or plain URL lists.
// format may be "html", "json", "urls" or "" to auto-detect.
func (s *Service) ImportBookmarks(format, content string, collectionID int64) (ImportResult, error) {
	res := ImportResult{Errors: []string{}}
	if len(content) > maxImportBytes {
		return res, errors.New("import file is larger than 10 MB")
	}
	if strings.TrimSpace(content) == "" {
		return res, errors.New("import file is empty")
	}
	if collectionID > 0 {
		if _, err := s.getCollection(collectionID); err != nil {
			return res, errors.New("collection not found")
		}
	}
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		trimmed := strings.TrimSpace(content)
		switch {
		case strings.HasPrefix(trimmed, "<") || strings.Contains(strings.ToLower(trimmed), "<dl"):
			format = "html"
		case strings.HasPrefix(trimmed, "[") || strings.HasPrefix(trimmed, "{"):
			format = "json"
		default:
			format = "urls"
		}
	}
	cache := map[string]int64{}
	switch format {
	case "html", "netscape":
		s.importNetscapeHTML(content, collectionID, cache, &res)
	case "json":
		if err := s.importJSONBookmarks(content, collectionID, cache, &res); err != nil {
			return res, err
		}
	case "urls", "txt", "text":
		s.importURLList(content, collectionID, cache, &res)
	default:
		return res, errors.New("format must be html, json or urls")
	}
	return res, nil
}

func (s *Service) importNetscapeHTML(content string, defaultCollectionID int64, cache map[string]int64, res *ImportResult) {
	stack := []string{}
	pendingFolder := ""
	items := 0
	for _, m := range importTokenRe.FindAllStringSubmatch(content, -1) {
		full := strings.ToLower(strings.TrimSpace(m[0]))
		switch {
		case strings.HasPrefix(full, "<dl"):
			if pendingFolder != "" && !isGenericImportFolder(pendingFolder) {
				stack = append(stack, pendingFolder)
			}
			pendingFolder = ""
		case strings.HasPrefix(full, "</dl"):
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case m[1] != "":
			pendingFolder = cleanMetaText(m[1], maxCollectionName)
		case m[2] != "" || m[3] != "":
			if items >= 5000 {
				res.Skipped++
				continue
			}
			attrs := parseTagAttrs(m[2])
			rawURL := strings.TrimSpace(attrs["href"])
			if rawURL == "" || strings.HasPrefix(strings.ToLower(rawURL), "javascript:") || strings.HasPrefix(rawURL, "#") || strings.HasPrefix(rawURL, "place:") {
				res.Skipped++
				continue
			}
			title := cleanMetaText(m[3], maxTitleChars)
			tags := []string{}
			if rawTags := strings.TrimSpace(attrs["tags"]); rawTags != "" {
				for _, part := range strings.Split(rawTags, ",") {
					if t := strings.TrimSpace(part); t != "" {
						tags = append(tags, t)
					}
				}
			}
			collection := ""
			if len(stack) > 0 {
				collection = stack[len(stack)-1]
			}
			item := importItem{URL: rawURL, Title: title, Tags: tags, Collection: collection}
			_, _ = s.importOne(item, defaultCollectionID, cache, res)
			items++
		}
	}
}

func (s *Service) importJSONBookmarks(content string, defaultCollectionID int64, cache map[string]int64, res *ImportResult) error {
	trimmed := strings.TrimSpace(content)
	var archive importJSONArchive
	var list []importJSONBookmark
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &list); err != nil {
			return fmt.Errorf("invalid bookmarks JSON: %v", err)
		}
	} else {
		if err := json.Unmarshal([]byte(trimmed), &archive); err != nil {
			return fmt.Errorf("invalid bookmarks JSON: %v", err)
		}
		list = archive.Bookmarks
		for _, c := range archive.Collections {
			if strings.TrimSpace(c.Name) == "" || isGenericImportFolder(c.Name) {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(c.Name))
			if _, ok := cache[key]; ok {
				continue
			}
			if existing, _ := s.collectionByName(c.Name); existing > 0 {
				cache[key] = existing
				continue
			}
			created, err := s.CreateCollection(CollectionInput{Name: c.Name, Description: c.Description, Color: c.Color, Icon: c.Icon})
			if err != nil {
				if existing, _ := s.collectionByName(c.Name); existing > 0 {
					cache[key] = existing
					continue
				}
				if len(res.Errors) < 20 {
					res.Errors = append(res.Errors, fmt.Sprintf("collection %q: %v", c.Name, err))
				}
				continue
			}
			cache[key] = created.ID
			res.CollectionsCreated++
		}
	}
	for i, jb := range list {
		if i >= 5000 {
			res.Skipped++
			continue
		}
		item := importItem{
			URL: jb.URL, Title: jb.Title, Description: jb.Description, NotesMD: jb.NotesMD,
			SiteName: jb.SiteName, Author: jb.Author, ContentType: jb.ContentType,
			Status: jb.Status, Source: jb.Source, Collection: jb.Collection, CollectionID: jb.CollectionID,
			Tags: jb.Tags, Favorite: jb.Favorite,
		}
		for _, h := range jb.Highlights {
			item.Highlights = append(item.Highlights, HighlightInput{Quote: h.Quote, Note: h.Note, Color: h.Color, Position: h.Position})
		}
		_, _ = s.importOne(item, defaultCollectionID, cache, res)
	}
	return nil
}

func (s *Service) importURLList(content string, defaultCollectionID int64, cache map[string]int64, res *ImportResult) {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	count := 0
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if count >= 5000 {
			res.Skipped++
			continue
		}
		urlPart := line
		title := ""
		if idx := strings.Index(line, " | "); idx >= 0 {
			urlPart = strings.TrimSpace(line[:idx])
			title = strings.TrimSpace(line[idx+3:])
		} else if idx := strings.IndexAny(line, " \t"); idx > 0 && strings.Contains(line[:idx], ".") {
			urlPart = strings.TrimSpace(line[:idx])
			title = strings.TrimSpace(line[idx:])
		}
		if urlPart == "" {
			res.Skipped++
			continue
		}
		_, _ = s.importOne(importItem{URL: urlPart, Title: title}, defaultCollectionID, cache, res)
		count++
	}
}

// --- Export ---

// ExportBookmarks writes all bookmarks to the exports folder as Netscape HTML
// or a JSON archive with collections and highlights.
func (s *Service) ExportBookmarks(format string) (ExportResult, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "html"
	}
	if format != "html" && format != "json" && format != "netscape" {
		return ExportResult{}, errors.New("format must be html or json")
	}
	if format == "netscape" {
		format = "html"
	}
	active, err := s.ListBookmarks(BookmarkFilter{View: "all", Limit: 1000})
	if err != nil {
		return ExportResult{}, err
	}
	archived, err := s.ListBookmarks(BookmarkFilter{View: "archived", Limit: 1000})
	if err != nil {
		return ExportResult{}, err
	}
	all := append(active, archived...)
	collections, err := s.ListCollections()
	if err != nil {
		return ExportResult{}, err
	}
	now := time.Now()
	fileName := "persona-bookmarks-" + now.Format("20060102-150405") + "." + format
	path := filepath.Join(s.exportsDir, fileName)
	_ = os.MkdirAll(s.exportsDir, 0o700)
	var data []byte
	if format == "json" {
		archive := exportArchive{
			Version: 1, ExportedAt: now.UTC().Format(time.RFC3339),
			Collections: collections, Bookmarks: []exportBookmark{},
		}
		for _, b := range all {
			highlights, err := s.ListHighlights(b.ID)
			if err != nil {
				return ExportResult{}, err
			}
			archive.Bookmarks = append(archive.Bookmarks, exportBookmark{Bookmark: b, Highlights: highlights})
		}
		data, err = json.MarshalIndent(archive, "", "  ")
		if err != nil {
			return ExportResult{}, err
		}
	} else {
		var sb strings.Builder
		sb.WriteString("<!DOCTYPE NETSCAPE-Bookmark-file-1>\n")
		sb.WriteString("<META HTTP-EQUIV=\"Content-Type\" CONTENT=\"text/html; charset=UTF-8\">\n")
		sb.WriteString("<TITLE>Persona Bookmarks</TITLE>\n<H1>Persona Bookmarks</H1>\n<DL><p>\n")
		byCollection := map[int64][]Bookmark{}
		unfiled := []Bookmark{}
		for _, b := range all {
			if b.CollectionID > 0 {
				byCollection[b.CollectionID] = append(byCollection[b.CollectionID], b)
			} else {
				unfiled = append(unfiled, b)
			}
		}
		for _, b := range unfiled {
			writeNetscapeBookmark(&sb, b)
		}
		for _, c := range collections {
			list := byCollection[c.ID]
			if len(list) == 0 {
				continue
			}
			sb.WriteString("  <DT><H3>" + html.EscapeString(c.Name) + "</H3>\n")
			sb.WriteString("  <DL><p>\n")
			for _, b := range list {
				writeNetscapeBookmark(&sb, b)
			}
			sb.WriteString("  </DL><p>\n")
		}
		sb.WriteString("</DL><p>\n")
		data = []byte(sb.String())
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return ExportResult{}, err
	}
	return ExportResult{Path: path, FileName: fileName, Format: format, Count: len(all)}, nil
}

func writeNetscapeBookmark(sb *strings.Builder, b Bookmark) {
	title := b.Title
	if strings.TrimSpace(title) == "" {
		title = b.Domain
	}
	if strings.TrimSpace(title) == "" {
		title = b.URL
	}
	attrs := `HREF="` + html.EscapeString(b.URL) + `"`
	if ts, err := time.Parse(time.RFC3339, b.CreatedAt); err == nil {
		attrs += ` ADD_DATE="` + strconv.FormatInt(ts.Unix(), 10) + `"`
	}
	if len(b.Tags) > 0 {
		attrs += ` TAGS="` + html.EscapeString(strings.Join(b.Tags, ",")) + `"`
	}
	sb.WriteString("  <DT><A " + attrs + ">" + html.EscapeString(title) + "</A>\n")
	if desc := strings.TrimSpace(b.Description); desc != "" {
		sb.WriteString("  <DD>" + html.EscapeString(desc) + "\n")
	}
}
