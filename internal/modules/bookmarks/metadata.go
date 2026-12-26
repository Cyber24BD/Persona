package bookmarks

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	maxFetchBytes    = 2 << 20 // 2 MB HTML cap
	getTimeout       = 15 * time.Second
	linkCheckWorkers = 4
)

var (
	metaTagRe      = regexp.MustCompile(`(?is)<meta\s+([^>]+)>`)
	linkTagRe      = regexp.MustCompile(`(?is)<link\s+([^>]+)>`)
	titleTagRe     = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	h1TagRe        = regexp.MustCompile(`(?is)<h1[^>]*>(.*?)</h1>`)
	tagAttrRe      = regexp.MustCompile(`(?is)([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+))`)
	commentRe      = regexp.MustCompile(`(?is)<!--.*?-->`)
	dropBlockRe    = compileTagBlockRe("script", "style", "noscript", "svg", "iframe", "form", "template", "canvas")
	dropEmptyRe    = compileTagBlockRe("nav", "header", "footer", "aside")
	articleBlockRe = regexp.MustCompile(`(?is)<article\b[^>]*>(.*?)</article>`)
	mainBlockRe    = regexp.MustCompile(`(?is)<main\b[^>]*>(.*?)</main>`)
	bodyBlockRe    = regexp.MustCompile(`(?is)<body\b[^>]*>(.*?)</body>`)
	stripTagRe     = regexp.MustCompile(`(?is)<[^>]+>`)
)

func compileTagBlockRe(tags ...string) *regexp.Regexp {
	parts := make([]string, 0, len(tags))
	for _, tag := range tags {
		parts = append(parts, `(?is)<`+tag+`\b[^>]*>.*?</`+tag+`\s*>`)
	}
	return regexp.MustCompile(strings.Join(parts, "|"))
}

var errBlockedAddress = errors.New("link points to a local or private network address")

func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		if v4[0] == 0 || v4[0] == 10 || v4[0] == 127 {
			return true
		}
		if v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
			return true
		}
		if v4[0] == 169 && v4[1] == 254 {
			return true
		}
		if v4[0] == 172 && v4[1] >= 16 && v4[1] <= 31 {
			return true
		}
		if v4[0] == 192 && v4[1] == 168 {
			return true
		}
		if v4[0] == 192 && v4[1] == 0 && v4[2] == 0 {
			return true
		}
		if v4[0] == 198 && (v4[1] == 18 || v4[1] == 19) {
			return true
		}
		if v4[0] >= 224 {
			return true
		}
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified()
}

func blockedHostname(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	return h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") ||
		strings.HasSuffix(h, ".internal") || h == "metadata.google.internal"
}

func (s *Service) httpClient() *http.Client {
	if s.client != nil {
		return s.client
	}
	dialer := &net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			if s.allowPrivateNet {
				return dialer.DialContext(ctx, network, addr)
			}
			if blockedHostname(host) {
				return nil, errBlockedAddress
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			if len(ips) == 0 {
				return nil, errors.New("host not found")
			}
			for _, ip := range ips {
				if isBlockedIP(ip.IP) {
					return nil, errBlockedAddress
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 12 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		MaxIdleConns:          8,
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   getTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 8 {
				return errors.New("too many redirects")
			}
			u := req.URL
			if u == nil || (u.Scheme != "http" && u.Scheme != "https") {
				return errors.New("redirect to an unsupported URL")
			}
			if !s.allowPrivateNet && blockedHostname(u.Hostname()) {
				return errBlockedAddress
			}
			return nil
		},
	}
	s.client = client
	return client
}

func fetchErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if errors.Is(err, errBlockedAddress) || strings.Contains(strings.ToLower(msg), "local or private network") {
		return "blocked: local/private network addresses are not fetched"
	}
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline"):
		return "the website took too long to respond"
	case strings.Contains(lower, "no such host") || strings.Contains(lower, "host not found"):
		return "could not resolve that website"
	case strings.Contains(lower, "certificate") || strings.Contains(lower, "tls"):
		return "the website's security certificate could not be verified"
	default:
		if len(msg) > 220 {
			msg = truncateRunes(msg, 220)
		}
		return msg
	}
}

func parseTagAttrs(raw string) map[string]string {
	out := map[string]string{}
	for _, m := range tagAttrRe.FindAllStringSubmatch(raw, -1) {
		if len(m) < 5 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(m[1]))
		val := m[2]
		if val == "" {
			val = m[3]
		}
		if val == "" {
			val = m[4]
		}
		out[key] = html.UnescapeString(strings.TrimSpace(val))
	}
	return out
}

func cleanMetaText(raw string, max int) string {
	raw = html.UnescapeString(raw)
	raw = stripTagRe.ReplaceAllString(raw, " ")
	raw = strings.Join(strings.Fields(raw), " ")
	if max > 0 && utf8.RuneCountInString(raw) > max {
		return truncateRunes(raw, max)
	}
	return raw
}

func extractReadableText(body string) string {
	body = commentRe.ReplaceAllString(body, " ")
	body = dropBlockRe.ReplaceAllString(body, " ")
	body = dropEmptyRe.ReplaceAllString(body, " ")
	region := body
	if m := articleBlockRe.FindStringSubmatch(body); len(m) == 2 {
		region = m[1]
	} else if m := mainBlockRe.FindStringSubmatch(body); len(m) == 2 {
		region = m[1]
	} else if m := bodyBlockRe.FindStringSubmatch(body); len(m) == 2 {
		region = m[1]
	}
	text := stripTagRe.ReplaceAllString(region, " ")
	text = html.UnescapeString(text)
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) > maxContentChars {
		text = truncateRunes(text, maxContentChars)
	}
	return strings.TrimSpace(text)
}

func extractPageMetadata(body []byte, base *url.URL) (title, description, siteName, author, favicon, image, ogType, canonical string, contentText string, wordCount, readingTime int) {
	raw := string(body)
	// Head metadata first.
	for _, m := range metaTagRe.FindAllStringSubmatch(raw, -1) {
		attrs := parseTagAttrs(m[1])
		key := strings.ToLower(strings.TrimSpace(attrs["property"]))
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(attrs["name"]))
		}
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(attrs["itemprop"]))
		}
		val := attrs["content"]
		if key == "" || val == "" {
			continue
		}
		switch key {
		case "og:title", "twitter:title":
			if title == "" {
				title = cleanMetaText(val, maxTitleChars)
			}
		case "og:description", "twitter:description", "description":
			if description == "" {
				description = cleanMetaText(val, 1200)
			}
		case "og:site_name", "application-name":
			if siteName == "" {
				siteName = cleanMetaText(val, 200)
			}
		case "article:author", "author":
			if author == "" {
				author = cleanMetaText(val, 200)
			}
		case "og:image", "og:image:url", "og:image:secure_url", "twitter:image", "twitter:image:src":
			if image == "" {
				image = resolveURL(base, val)
				if image == "" {
					image = resolveURL(base, cleanMetaText(val, maxURLChars))
				}
			}
		case "og:type":
			if ogType == "" {
				ogType = strings.ToLower(strings.TrimSpace(val))
			}
		}
	}
	for _, m := range linkTagRe.FindAllStringSubmatch(raw, -1) {
		attrs := parseTagAttrs(m[1])
		rel := strings.ToLower(attrs["rel"])
		href := resolveURL(base, attrs["href"])
		if rel == "canonical" && canonical == "" && href != "" {
			canonical = href
		}
		if href != "" && favicon == "" {
			for _, part := range strings.Fields(rel) {
				if part == "icon" || part == "shortcut" || part == "apple-touch-icon" || part == "mask-icon" {
					favicon = href
					break
				}
			}
		}
	}
	if title == "" {
		if m := titleTagRe.FindStringSubmatch(raw); len(m) == 2 {
			title = cleanMetaText(m[1], maxTitleChars)
		}
	}
	if title == "" {
		if m := h1TagRe.FindStringSubmatch(raw); len(m) == 2 {
			title = cleanMetaText(m[1], maxTitleChars)
		}
	}
	contentText = extractReadableText(raw)
	wordCount = len(strings.Fields(contentText))
	if wordCount > 0 {
		readingTime = (wordCount + 219) / 220
		if readingTime < 1 {
			readingTime = 1
		}
	}
	return
}

func (s *Service) fetchPageMetadata(rawURL string) (MetadataPreview, error) {
	cleanURL, canonical, domain, err := normalizeBookmarkURL(rawURL)
	if err != nil {
		return MetadataPreview{}, err
	}
	preview := MetadataPreview{
		URL: cleanURL, CanonicalURL: canonical, Domain: domain,
		ContentType:    deriveContentType(cleanURL, domain, ""),
		MetadataStatus: "error", LinkStatus: "unknown",
	}
	ctx, cancel := context.WithTimeout(context.Background(), getTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cleanURL, nil)
	if err != nil {
		preview.MetadataError = "enter a valid http or https URL"
		return preview, errors.New(preview.MetadataError)
	}
	req.Header.Set("User-Agent", "PersonaBookmarks/0.1 (+local personal bookmark manager)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
	resp, err := s.httpClient().Do(req)
	if err != nil {
		msg := fetchErrorMessage(err)
		preview.MetadataError = msg
		preview.LinkStatus = "broken"
		preview.LinkFinalURL = cleanURL
		return preview, errors.New(msg)
	}
	defer resp.Body.Close()
	finalURL := cleanURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	preview.LinkStatusCode = resp.StatusCode
	preview.LinkFinalURL = finalURL
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		_, finalCanonical, _, finalErr := normalizeBookmarkURL(finalURL)
		if finalErr == nil && finalCanonical != "" && finalCanonical != canonical {
			preview.LinkStatus = "redirect"
		} else {
			preview.LinkStatus = "ok"
		}
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		preview.LinkStatus = "blocked"
	default:
		preview.LinkStatus = "broken"
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := fmt.Sprintf("server returned HTTP %d", resp.StatusCode)
		preview.MetadataError = msg
		return preview, errors.New(msg)
	}

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxFetchBytes+1))
	if readErr != nil {
		msg := fetchErrorMessage(readErr)
		preview.MetadataStatus = "error"
		preview.MetadataError = msg
		return preview, errors.New(msg)
	}
	if len(body) > maxFetchBytes {
		body = body[:maxFetchBytes]
	}
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	isHTML := contentType == "" || strings.Contains(contentType, "html") || strings.Contains(contentType, "xml")
	if !isHTML {
		preview.ContentType = deriveContentType(cleanURL, domain, contentType)
		preview.MetadataStatus = "ok"
		return preview, nil
	}
	var base *url.URL
	if parsed, err := url.Parse(finalURL); err == nil {
		base = parsed
	}
	title, desc, site, author, favicon, image, ogType, canonicalLink, contentText, words, reading := extractPageMetadata(body, base)
	preview.Title = title
	preview.Description = desc
	preview.SiteName = site
	preview.Author = author
	preview.FaviconURL = favicon
	if preview.FaviconURL == "" && base != nil {
		preview.FaviconURL = base.Scheme + "://" + base.Host + "/favicon.ico"
	}
	preview.ImageURL = image
	preview.ContentType = deriveContentType(cleanURL, domain, ogType)
	if canonicalLink != "" {
		if _, pageCanon, _, err := normalizeBookmarkURL(canonicalLink); err == nil && pageCanon != "" {
			preview.CanonicalURL = pageCanon
		}
	}
	preview.ContentText = contentText
	preview.WordCount = words
	preview.ReadingTimeMin = reading
	preview.MetadataStatus = "ok"
	preview.MetadataError = ""
	return preview, nil
}

// PreviewMetadata fetches page details without saving anything.
func (s *Service) PreviewMetadata(rawURL string) (MetadataPreview, error) {
	return s.fetchPageMetadata(rawURL)
}

// RefreshMetadata refetches page details for a saved bookmark and records any
// fetch error on the bookmark without losing the existing data.
func (s *Service) RefreshMetadata(id int64) (Bookmark, error) {
	cur, err := s.getBookmark(id)
	if err != nil {
		return Bookmark{}, err
	}
	preview, fetchErr := s.fetchPageMetadata(cur.URL)
	now := nowRFC()
	if fetchErr != nil {
		if _, err := s.db.DB().Exec(
			`UPDATE bookmarks SET metadata_status = 'error', metadata_error = ?, fetched_at = ?,
			 link_status = ?, link_status_code = ?, link_final_url = ?, link_checked_at = ?, updated_at = ? WHERE id = ?`,
			truncateRunes(preview.MetadataError, 300), now, preview.LinkStatus, preview.LinkStatusCode,
			preview.LinkFinalURL, now, now, id,
		); err != nil {
			return Bookmark{}, err
		}
		return s.getBookmark(id)
	}
	title := cur.Title
	if preview.Title != "" {
		title = preview.Title
	}
	description := cur.Description
	if preview.Description != "" {
		description = preview.Description
	}
	site := cur.SiteName
	if preview.SiteName != "" {
		site = preview.SiteName
	}
	author := cur.Author
	if preview.Author != "" {
		author = preview.Author
	}
	favicon := cur.FaviconURL
	if preview.FaviconURL != "" {
		favicon = preview.FaviconURL
	}
	image := cur.ImageURL
	if preview.ImageURL != "" {
		image = preview.ImageURL
	}
	contentText := preview.ContentText
	ct := preview.ContentType
	if !validContentType(ct) || ct == "" {
		ct = cur.ContentType
	}
	if _, err := s.db.DB().Exec(
		`UPDATE bookmarks SET title = ?, description = ?, site_name = ?, author = ?, favicon_url = ?, image_url = ?,
		 content_type = ?, reading_time_min = ?, word_count = ?, content_text = ?,
		 metadata_status = 'ok', metadata_error = '', fetched_at = ?,
		 link_status = ?, link_status_code = ?, link_final_url = ?, link_checked_at = ?, updated_at = ? WHERE id = ?`,
		title, description, site, author, favicon, image, ct, preview.ReadingTimeMin, preview.WordCount, contentText,
		now, preview.LinkStatus, preview.LinkStatusCode, preview.LinkFinalURL, now, now, id,
	); err != nil {
		return Bookmark{}, err
	}
	return s.getBookmark(id)
}

// --- Link health ---

type linkProbe struct {
	status   string
	code     int
	finalURL string
}

func (s *Service) probeLink(rawURL string) linkProbe {
	cleanURL, canonical, _, err := normalizeBookmarkURL(rawURL)
	if err != nil {
		return linkProbe{status: "broken", code: 0, finalURL: rawURL}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cleanURL, nil)
	if err != nil {
		return linkProbe{status: "broken", code: 0, finalURL: cleanURL}
	}
	req.Header.Set("User-Agent", "PersonaBookmarks/0.1 (+local personal bookmark manager)")
	req.Header.Set("Accept", "*/*")
	resp, err := s.httpClient().Do(req)
	if err != nil {
		status := "broken"
		if errors.Is(err, errBlockedAddress) || strings.Contains(strings.ToLower(err.Error()), "local or private network") {
			status = "blocked"
		}
		return linkProbe{status: status, code: 0, finalURL: cleanURL}
	}
	_ = resp.Body.Close()
	finalURL := cleanURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	code := resp.StatusCode
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden || code == http.StatusTooManyRequests:
		return linkProbe{status: "blocked", code: code, finalURL: finalURL}
	case code >= 400:
		return linkProbe{status: "broken", code: code, finalURL: finalURL}
	case code >= 300:
		return linkProbe{status: "redirect", code: code, finalURL: finalURL}
	default:
		if _, finalCanonical, _, err := normalizeBookmarkURL(finalURL); err == nil && finalCanonical != canonical && finalCanonical != "" {
			return linkProbe{status: "redirect", code: code, finalURL: finalURL}
		}
		return linkProbe{status: "ok", code: code, finalURL: finalURL}
	}
}

func (s *Service) updateLinkProbe(id int64, probe linkProbe) error {
	now := nowRFC()
	_, err := s.db.DB().Exec(
		`UPDATE bookmarks SET link_status = ?, link_status_code = ?, link_final_url = ?, link_checked_at = ?, updated_at = ? WHERE id = ?`,
		probe.status, probe.code, probe.finalURL, now, now, id,
	)
	return err
}

// CheckBookmarkLink checks one bookmark's URL and updates its link health.
func (s *Service) CheckBookmarkLink(id int64) (Bookmark, error) {
	cur, err := s.getBookmark(id)
	if err != nil {
		return Bookmark{}, err
	}
	probe := s.probeLink(cur.URL)
	if err := s.updateLinkProbe(id, probe); err != nil {
		return Bookmark{}, err
	}
	return s.getBookmark(id)
}

// CheckBookmarks checks the given bookmark IDs, or the least-recently checked
// active bookmarks when ids is empty. Network probes run in parallel and DB
// updates are applied sequentially (single SQLite connection).
func (s *Service) CheckBookmarks(ids []int64, limit int) (LinkCheckResult, error) {
	out := LinkCheckResult{Bookmarks: []Bookmark{}}
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	var targets []int64
	if len(ids) > 0 {
		if len(ids) > 50 {
			return out, errors.New("check at most 50 links at a time")
		}
		seen := map[int64]bool{}
		for _, id := range ids {
			if id <= 0 || seen[id] {
				continue
			}
			seen[id] = true
			targets = append(targets, id)
		}
		// Filter to existing ids in one query.
		args := []any{}
		for _, id := range targets {
			args = append(args, id)
		}
		rows, err := s.db.DB().Query(`SELECT id FROM bookmarks WHERE id IN (`+placeholders(len(targets))+`)`, args...)
		if err != nil {
			return out, err
		}
		filtered := []int64{}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return out, err
			}
			filtered = append(filtered, id)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return out, err
		}
		_ = rows.Close()
		targets = filtered
	} else {
		rows, err := s.db.DB().Query(
			`SELECT id FROM bookmarks WHERE status != 'archived'
			 ORDER BY CASE WHEN link_checked_at = '' THEN 0 ELSE 1 END, link_checked_at ASC, id ASC LIMIT ?`, limit)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return out, err
			}
			targets = append(targets, id)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return out, err
		}
		_ = rows.Close()
	}
	if len(targets) == 0 {
		return out, nil
	}
	type probeTarget struct {
		id  int64
		url string
	}
	probes := make([]probeTarget, 0, len(targets))
	for _, id := range targets {
		b, err := s.getBookmark(id)
		if err != nil {
			continue
		}
		probes = append(probes, probeTarget{id: id, url: b.URL})
	}
	results := make([]linkProbe, len(probes))
	_ = s.httpClient() // initialize the shared client before concurrent probes
	sem := make(chan struct{}, linkCheckWorkers)
	var wg sync.WaitGroup
	for i, item := range probes {
		wg.Add(1)
		go func(idx int, u string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[idx] = s.probeLink(u)
		}(i, item.url)
	}
	wg.Wait()
	// Sequential DB updates.
	for i, item := range probes {
		if err := s.updateLinkProbe(item.id, results[i]); err != nil {
			return out, err
		}
		out.Checked++
		switch results[i].status {
		case "ok":
			out.Ok++
		case "redirect":
			out.Redirect++
		case "broken":
			out.Broken++
		case "blocked":
			out.Blocked++
		}
		b, err := s.getBookmark(item.id)
		if err == nil {
			out.Bookmarks = append(out.Bookmarks, b)
		}
	}
	return out, nil
}
