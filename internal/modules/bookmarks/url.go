package bookmarks

import (
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"
)

var trackingQueryKeys = map[string]bool{
	"utm_source": true, "utm_medium": true, "utm_campaign": true, "utm_term": true, "utm_content": true, "utm_id": true,
	"fbclid": true, "gclid": true, "dclid": true, "gbraid": true, "wbraid": true, "yclid": true,
	"mc_cid": true, "mc_eid": true, "igshid": true, "mkt_tok": true, "_hsenc": true, "_hsmi": true,
	"ref": true, "ref_src": true, "ref_url": true, "spm": true,
}

// normalizeBookmarkURL validates and canonicalizes a user-entered link. It
// prepends https:// when the scheme is missing.
func normalizeBookmarkURL(raw string) (cleanURL, canonicalURL, domain string, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", "", errors.New("url is required")
	}
	if utf8.RuneCountInString(raw) > maxURLChars {
		return "", "", "", errors.New("url is too long")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", "", errors.New("enter a valid http or https URL")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", "", "", errors.New("only http and https links are supported")
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" || strings.ContainsAny(host, " \t\r\n") {
		return "", "", "", errors.New("enter a valid http or https URL")
	}
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	u.Scheme = scheme
	if port != "" {
		u.Host = host + ":" + port
	} else {
		u.Host = host
	}
	u.User = nil
	u.Fragment = ""
	cleanURL = u.String()

	cu, err := url.Parse(cleanURL)
	if err != nil {
		return "", "", "", errors.New("enter a valid http or https URL")
	}
	canonicalHost := strings.TrimPrefix(host, "www.")
	cu.Host = canonicalHost
	if port != "" {
		cu.Host += ":" + port
	}
	path := strings.TrimRight(cu.Path, "/")
	if path == "" && cu.RawPath != "" {
		path = ""
	}
	cu.Path = path
	if cu.RawQuery != "" {
		values, err := url.ParseQuery(cu.RawQuery)
		if err == nil {
			for key := range values {
				if trackingQueryKeys[strings.ToLower(key)] || strings.HasPrefix(strings.ToLower(key), "utm_") {
					values.Del(key)
				}
			}
			cu.RawQuery = values.Encode()
		}
	}
	if cu.RawQuery == "" {
		cu.ForceQuery = false
	}
	cu.Fragment = ""
	canonicalURL = cu.String()
	if canonicalURL == "" {
		canonicalURL = cleanURL
	}
	domain = canonicalHost
	return cleanURL, canonicalURL, domain, nil
}

func resolveURL(base *url.URL, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if !u.IsAbs() {
		if base == nil {
			return ""
		}
		u = base.ResolveReference(u)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	u.Fragment = ""
	return u.String()
}

func deriveContentType(rawURL, domain, ogType string) string {
	t := strings.ToLower(strings.TrimSpace(ogType))
	switch {
	case strings.HasPrefix(t, "video"):
		return "video"
	case strings.HasPrefix(t, "music") || strings.HasPrefix(t, "audio"):
		return "audio"
	case strings.HasPrefix(t, "product"):
		return "product"
	case t == "article":
		return "article"
	}
	u, err := url.Parse(rawURL)
	path := ""
	if err == nil {
		path = strings.ToLower(u.Path)
	}
	ext := ""
	if i := strings.LastIndex(path, "."); i >= 0 && i < len(path)-1 {
		ext = path[i+1:]
	}
	switch ext {
	case "mp4", "m4v", "webm", "mov", "mkv":
		return "video"
	case "mp3", "wav", "flac", "ogg", "m4a", "opus":
		return "audio"
	case "png", "jpg", "jpeg", "gif", "webp", "svg", "bmp", "avif":
		return "image"
	case "pdf", "doc", "docx", "ppt", "pptx", "xls", "xlsx", "txt", "md", "csv", "epub":
		return "document"
	}
	d := strings.ToLower(domain)
	switch {
	case strings.Contains(d, "youtube.") || d == "youtu.be" || strings.Contains(d, "vimeo.") || strings.Contains(d, "twitch.tv") || strings.Contains(d, "loom.com"):
		return "video"
	case strings.Contains(d, "github.") || strings.Contains(d, "gitlab.") || strings.Contains(d, "codeberg.") || strings.Contains(d, "bitbucket."):
		return "code"
	case strings.Contains(d, "spotify.") || strings.Contains(d, "soundcloud.") || strings.Contains(d, "podcasts."):
		return "audio"
	case d == "x.com" || d == "twitter.com" || strings.Contains(d, "instagram.") || strings.Contains(d, "facebook.") || strings.Contains(d, "linkedin.") || strings.Contains(d, "reddit.") || strings.Contains(d, "threads.") || strings.Contains(d, "mastodon"):
		return "social"
	case strings.Contains(d, "amazon.") || strings.Contains(d, "shopify.") || strings.Contains(d, "etsy.") || strings.Contains(d, "ebay.") || strings.Contains(d, "aliexpress."):
		return "product"
	}
	return "article"
}
