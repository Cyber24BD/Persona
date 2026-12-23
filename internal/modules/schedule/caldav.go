package schedule

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxCalDAVBody = 10 * 1024 * 1024

type caldavProvider struct {
	svc *Service
}

type caldavChanged struct {
	href string
	etag string
}

type davHref struct {
	Href string `xml:"href"`
}

type davProp struct {
	GetETag              string          `xml:"getetag"`
	CalendarData         string          `xml:"calendar-data"`
	DisplayName          string          `xml:"displayname"`
	GetLastModified      string          `xml:"getlastmodified"`
	CurrentUserPrincipal davHref         `xml:"current-user-principal"`
	CalendarHomeSet      davHref         `xml:"calendar-home-set"`
	ResourceType         davResourceType `xml:"resourcetype"`
}

type davResourceType struct {
	Collection []struct{} `xml:"collection"`
	Calendar   []struct{} `xml:"calendar"`
}

type davPropstat struct {
	Prop   davProp `xml:"prop"`
	Status string  `xml:"status"`
}

type davResponse struct {
	Href      string        `xml:"href"`
	Status    string        `xml:"status"`
	Propstats []davPropstat `xml:"propstat"`
}

type davMultistatus struct {
	Responses []davResponse `xml:"response"`
	SyncToken string        `xml:"sync-token"`
}

func httpStatusCode(line string) int {
	fields := strings.Fields(strings.TrimSpace(line))
	if len(fields) >= 2 {
		if code := parseIntSafe(fields[1]); code > 0 {
			return code
		}
	}
	return 0
}

func parseIntSafe(raw string) int {
	n := 0
	if raw == "" {
		return 0
	}
	for _, r := range raw {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
		if n > 999 {
			return 0
		}
	}
	return n
}

func davResponseInfo(resp davResponse) (href string, code int, prop davProp) {
	href = strings.TrimSpace(resp.Href)
	code = httpStatusCode(resp.Status)
	if code == 0 {
		for _, ps := range resp.Propstats {
			c := httpStatusCode(ps.Status)
			if c == 200 || c == 0 {
				prop = ps.Prop
				code = 200
				break
			}
		}
		if code == 0 && len(resp.Propstats) > 0 {
			prop = resp.Propstats[0].Prop
			code = httpStatusCode(resp.Propstats[0].Status)
		}
	}
	if code == 0 {
		code = 200
	}
	return href, code, prop
}

func resolveDAVURL(base *url.URL, href string) string {
	ref, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return strings.TrimSpace(href)
	}
	return base.ResolveReference(ref).String()
}

func caldavCollectionBase(raw string) (*url.URL, string, error) {
	if err := validHTTPURL(raw); err != nil {
		return nil, "", err
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, "", errors.New("CalDAV URL is invalid")
	}
	// Resolution and child paths need a directory base.
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	return u, u.String(), nil
}

func caldavRequest(ctx context.Context, method, target, body, username, password string, headers map[string]string) (int, []byte, http.Header, error) {
	if err := validHTTPURL(target); err != nil {
		return 0, nil, nil, err
	}
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return 0, nil, nil, errors.New("could not build the CalDAV request")
	}
	req.SetBasicAuth(username, password)
	req.Header.Set("User-Agent", "Persona/0.1.0")
	if body != "" {
		req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return 0, nil, nil, errors.New("could not reach the CalDAV server")
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCalDAVBody+1))
	if err != nil {
		return resp.StatusCode, nil, resp.Header, errors.New("could not read the CalDAV response")
	}
	if len(data) > maxCalDAVBody {
		return resp.StatusCode, nil, resp.Header, errors.New("CalDAV response is larger than the 10 MB limit")
	}
	return resp.StatusCode, data, resp.Header, nil
}

func caldavStatusError(status int, data []byte) error {
	switch status {
	case http.StatusUnauthorized:
		return errors.New("CalDAV sign-in failed. Check the username and app password.")
	case http.StatusForbidden:
		return errors.New("CalDAV access was denied for this calendar.")
	case http.StatusNotFound:
		return errors.New("CalDAV calendar was not found.")
	case http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return errors.New("this CalDAV server does not support the requested calendar operation")
	default:
		msg := strings.TrimSpace(string(data))
		if len(msg) > 160 {
			msg = msg[:160]
		}
		if msg == "" {
			msg = http.StatusText(status)
		}
		return fmt.Errorf("CalDAV returned %d: %s", status, msg)
	}
}

func propfindBody(props string) string {
	return `<?xml version="1.0" encoding="utf-8"?>` +
		`<d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav"><d:prop>` + props + `</d:prop></d:propfind>`
}

func parseDAVMultistatus(data []byte) (davMultistatus, error) {
	var ms davMultistatus
	if err := xml.Unmarshal(data, &ms); err != nil {
		return davMultistatus{}, errors.New("CalDAV returned an unreadable XML response")
	}
	return ms, nil
}

// DiscoverCalDAV finds calendar collections reachable from a CalDAV server
// URL or principal URL. Credentials are used for this single request chain
// and are not stored until an account is created.
func (s *Service) DiscoverCalDAV(serverURL, username, password string) ([]CalDAVCalendarChoice, error) {
	serverURL = strings.TrimSpace(serverURL)
	username = strings.TrimSpace(username)
	if err := validHTTPURL(serverURL); err != nil {
		return nil, err
	}
	if username == "" || password == "" {
		return nil, errors.New("CalDAV username and password are required to discover calendars")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	base, _, err := caldavCollectionBase(serverURL)
	if err != nil {
		return nil, err
	}
	propBody := propfindBody(`<d:resourcetype/><d:displayname/><d:current-user-principal/><d:calendar-home-set/>`)
	status, data, _, err := caldavRequest(ctx, "PROPFIND", serverURL, propBody, username, password, map[string]string{"Depth": "0"})
	if err != nil {
		return nil, err
	}
	if status != http.StatusMultiStatus && status != http.StatusOK {
		return nil, caldavStatusError(status, data)
	}
	var rootProp davProp
	if ms, err := parseDAVMultistatus(data); err == nil {
		for _, r := range ms.Responses {
			_, _, p := davResponseInfo(r)
			if len(p.ResourceType.Calendar) > 0 {
				return []CalDAVCalendarChoice{{
					URL: serverURL, Name: caldavDisplayName(p.DisplayName, serverURL), Color: "#0f7a7a",
				}}, nil
			}
			if p.CurrentUserPrincipal.Href != "" || p.CalendarHomeSet.Href != "" {
				rootProp = p
			}
		}
	} else {
		return nil, err
	}
	homeHref := strings.TrimSpace(rootProp.CalendarHomeSet.Href)
	principalHref := strings.TrimSpace(rootProp.CurrentUserPrincipal.Href)
	if homeHref == "" && principalHref != "" {
		principalURL := resolveDAVURL(base, principalHref)
		status, data, _, err = caldavRequest(ctx, "PROPFIND", principalURL, propfindBody(`<d:calendar-home-set/>`), username, password, map[string]string{"Depth": "0"})
		if err != nil {
			return nil, err
		}
		if status != http.StatusMultiStatus && status != http.StatusOK {
			return nil, caldavStatusError(status, data)
		}
		ms, err := parseDAVMultistatus(data)
		if err != nil {
			return nil, err
		}
		for _, r := range ms.Responses {
			_, _, p := davResponseInfo(r)
			if strings.TrimSpace(p.CalendarHomeSet.Href) != "" {
				homeHref = strings.TrimSpace(p.CalendarHomeSet.Href)
				break
			}
		}
	}
	homeURL := resolveDAVURL(base, homeHref)
	if homeHref == "" {
		// The user may already have supplied a calendar home or collection URL.
		homeURL = strings.TrimSpace(serverURL)
	}
	homeBase, err := url.Parse(homeURL)
	if err != nil {
		return nil, errors.New("CalDAV calendar home URL is invalid")
	}
	status, data, _, err = caldavRequest(ctx, "PROPFIND", homeURL, propfindBody(`<d:resourcetype/><d:displayname/>`), username, password, map[string]string{"Depth": "1"})
	if err != nil {
		return nil, err
	}
	if status != http.StatusMultiStatus && status != http.StatusOK {
		return nil, caldavStatusError(status, data)
	}
	ms, err := parseDAVMultistatus(data)
	if err != nil {
		return nil, err
	}
	out := []CalDAVCalendarChoice{}
	seen := map[string]bool{}
	for _, r := range ms.Responses {
		href, code, p := davResponseInfo(r)
		if code != 200 || href == "" || len(p.ResourceType.Calendar) == 0 {
			continue
		}
		full := resolveDAVURL(homeBase, href)
		if seen[full] {
			continue
		}
		seen[full] = true
		name := strings.TrimSpace(p.DisplayName)
		if name == "" {
			name = caldavDisplayName("", full)
		}
		out = append(out, CalDAVCalendarChoice{URL: full, Name: name, Color: "#0f7a7a"})
	}
	if len(out) == 0 {
		return nil, errors.New("no CalDAV calendars were found at that URL")
	}
	return out, nil
}

func caldavDisplayName(displayName, rawURL string) string {
	if name := strings.TrimSpace(displayName); name != "" {
		return name
	}
	if u, err := url.Parse(rawURL); err == nil {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) > 0 && parts[len(parts)-1] != "" {
			if decoded, err := url.PathUnescape(parts[len(parts)-1]); err == nil {
				return decoded
			}
			return parts[len(parts)-1]
		}
		if u.Host != "" {
			return u.Host
		}
	}
	return "CalDAV calendar"
}

func (s *Service) caldavCredentials(acc CalendarAccount) (string, string, error) {
	username := strings.TrimSpace(acc.Username)
	if username == "" {
		return "", "", errors.New("CalDAV username is missing")
	}
	sec := s.secretStore()
	if sec == nil {
		return "", "", errors.New("secure storage is not available")
	}
	password, err := sec.Get(calendarPasswordSecret(acc.ID))
	if err != nil || strings.TrimSpace(password) == "" {
		return "", "", errors.New("CalDAV password is missing. Edit the calendar and enter it again.")
	}
	return username, password, nil
}

func caldavSyncReport(ctx context.Context, collectionURL, username, password, token string) (davMultistatus, int, error) {
	body := `<?xml version="1.0" encoding="utf-8"?>` +
		`<d:sync-collection xmlns:d="DAV:"><d:sync-token>` + xmlEscape(token) + `</d:sync-token><d:sync-level>1</d:sync-level>` +
		`<d:prop><d:getetag/></d:prop></d:sync-collection>`
	status, data, _, err := caldavRequest(ctx, "REPORT", collectionURL, body, username, password, map[string]string{"Depth": "1"})
	if err != nil {
		return davMultistatus{}, status, err
	}
	if status != http.StatusMultiStatus {
		return davMultistatus{}, status, caldavStatusError(status, data)
	}
	ms, err := parseDAVMultistatus(data)
	if err != nil {
		return davMultistatus{}, status, err
	}
	return ms, status, nil
}

func caldavLegacyListing(ctx context.Context, collectionURL, username, password, base string) (davMultistatus, error) {
	body := propfindBody(`<d:getetag/><d:resourcetype/>`)
	status, data, _, err := caldavRequest(ctx, "PROPFIND", collectionURL, body, username, password, map[string]string{"Depth": "1"})
	if err != nil {
		return davMultistatus{}, err
	}
	if status != http.StatusMultiStatus && status != http.StatusOK {
		return davMultistatus{}, caldavStatusError(status, data)
	}
	return parseDAVMultistatus(data)
}

func (p *caldavProvider) fetch(ctx context.Context, acc CalendarAccount, mappings map[string]eventMapping) (remoteFetch, error) {
	username, password, err := p.svc.caldavCredentials(acc)
	if err != nil {
		return remoteFetch{}, err
	}
	base, collectionURL, err := caldavCollectionBase(acc.ServerURL)
	if err != nil {
		return remoteFetch{}, err
	}
	out := remoteFetch{Items: []remoteItem{}}
	token := strings.TrimSpace(acc.DeltaToken)
	ms, status, reportErr := caldavSyncReport(ctx, collectionURL, username, password, token)
	if reportErr != nil && token != "" {
		// Expired/invalid sync token: fall back to a fresh initial sync.
		token = ""
		ms, status, reportErr = caldavSyncReport(ctx, collectionURL, username, password, "")
	}
	legacy := false
	if reportErr != nil {
		if status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusNotFound {
			return remoteFetch{}, reportErr
		}
		// Server may not implement RFC 6578 sync-collection.
		lms, legacyErr := caldavLegacyListing(ctx, collectionURL, username, password, collectionURL)
		if legacyErr != nil {
			return remoteFetch{}, legacyErr
		}
		ms = lms
		legacy = true
	}
	initial := strings.TrimSpace(token) == ""
	active := []string{}
	changed := []caldavChanged{}
	for _, r := range ms.Responses {
		href, code, prop := davResponseInfo(r)
		if href == "" {
			continue
		}
		full := resolveDAVURL(base, href)
		if legacy {
			// Skip the collection itself (no ETag).
			if strings.TrimSpace(prop.GetETag) == "" {
				continue
			}
			active = append(active, full)
			etag := strings.TrimSpace(prop.GetETag)
			if m, ok := mappings[full]; ok && m.RemoteETag != "" && m.RemoteETag == etag {
				continue
			}
			changed = append(changed, caldavChanged{href: full, etag: etag})
			continue
		}
		if code == http.StatusNotFound || code == http.StatusGone {
			if !initial {
				out.Items = append(out.Items, remoteItem{RemoteID: full, Deleted: true})
			}
			continue
		}
		if code != 200 {
			continue
		}
		etag := strings.TrimSpace(prop.GetETag)
		if initial {
			active = append(active, full)
		}
		if strings.TrimRight(full, "/") == strings.TrimRight(collectionURL, "/") {
			continue
		}
		if m, ok := mappings[full]; ok && etag != "" && m.RemoteETag == etag {
			continue
		}
		changed = append(changed, caldavChanged{href: full, etag: etag})
	}
	for _, c := range changed {
		item, err := p.getAt(ctx, username, password, c.href)
		if errors.Is(err, errRemoteNotFound) {
			if !initial || legacy {
				if !legacy {
					out.Items = append(out.Items, remoteItem{RemoteID: c.href, Deleted: true})
				}
				continue
			}
			continue
		}
		if err != nil {
			return remoteFetch{}, err
		}
		if item.ETag == "" {
			item.ETag = c.etag
		}
		out.Items = append(out.Items, item)
	}
	out.Snapshot = initial || legacy
	if out.Snapshot {
		out.ActiveIDs = active
	}
	if legacy {
		out.NextToken = ""
	} else {
		out.NextToken = strings.TrimSpace(ms.SyncToken)
	}
	return out, nil
}

func (p *caldavProvider) getAt(ctx context.Context, username, password, target string) (remoteItem, error) {
	status, data, headers, err := caldavRequest(ctx, http.MethodGet, target, "", username, password, nil)
	if err != nil {
		return remoteItem{}, err
	}
	if status == http.StatusNotFound || status == http.StatusGone {
		return remoteItem{}, errRemoteNotFound
	}
	if status != http.StatusOK {
		return remoteItem{}, caldavStatusError(status, data)
	}
	events, err := parseICS(string(data))
	if err != nil {
		return remoteItem{}, errors.New("CalDAV event did not contain valid iCalendar data")
	}
	if len(events) == 0 {
		return remoteItem{}, errors.New("CalDAV event did not contain a VEVENT")
	}
	ev := events[0]
	updatedAt := ""
	if lm := strings.TrimSpace(headers.Get("Last-Modified")); lm != "" {
		if t, err := http.ParseTime(lm); err == nil {
			updatedAt = t.UTC().Format(time.RFC3339)
		}
	}
	return remoteItem{
		RemoteID:        target,
		UID:             ev.UID,
		ETag:            strings.TrimSpace(headers.Get("ETag")),
		UpdatedAt:       updatedAt,
		Title:           ev.Title,
		Description:     ev.Description,
		Location:        ev.Location,
		Category:        ev.Category,
		StartAt:         ev.StartAt,
		EndAt:           ev.EndAt,
		AllDay:          ev.AllDay,
		RRule:           ev.RRule,
		RRuleUntil:      ev.RRuleUntil,
		ReminderMinutes: ev.ReminderMinutes,
	}, nil
}

func (p *caldavProvider) get(ctx context.Context, acc CalendarAccount, remoteID string) (remoteItem, error) {
	username, password, err := p.svc.caldavCredentials(acc)
	if err != nil {
		return remoteItem{}, err
	}
	return p.getAt(ctx, username, password, remoteID)
}

func caldavFold(line string) string {
	return foldICSLine(line) + "\r\n"
}

func caldavBuildICS(row eventRow) string {
	start, _ := time.Parse(time.RFC3339, row.StartAt)
	end, _ := time.Parse(time.RFC3339, row.EndAt)
	if start.IsZero() {
		start = time.Now().UTC()
	}
	if end.IsZero() || !end.After(start) {
		if row.AllDay {
			end = start.AddDate(0, 0, 1)
		} else {
			end = start.Add(time.Hour)
		}
	}
	uid := strings.TrimSpace(row.UID)
	if uid == "" {
		uid = randomUID()
	}
	var b strings.Builder
	b.WriteString(caldavFold("BEGIN:VCALENDAR"))
	b.WriteString(caldavFold("VERSION:2.0"))
	b.WriteString(caldavFold("PRODID:-//Persona//AI Personal Manager//EN"))
	b.WriteString(caldavFold("CALSCALE:GREGORIAN"))
	b.WriteString(caldavFold("BEGIN:VEVENT"))
	b.WriteString(caldavFold("UID:" + escapeICS(uid)))
	b.WriteString(caldavFold("DTSTAMP:" + time.Now().UTC().Format("20060102T150405Z")))
	if row.AllDay {
		s := start.In(time.Local)
		e := end.In(time.Local)
		startDay := time.Date(s.Year(), s.Month(), s.Day(), 0, 0, 0, 0, time.Local)
		endDay := time.Date(e.Year(), e.Month(), e.Day(), 0, 0, 0, 0, time.Local)
		if !endDay.After(startDay) {
			endDay = startDay.AddDate(0, 0, 1)
		}
		b.WriteString(caldavFold("DTSTART;VALUE=DATE:" + startDay.Format("20060102")))
		b.WriteString(caldavFold("DTEND;VALUE=DATE:" + endDay.Format("20060102")))
	} else {
		b.WriteString(caldavFold("DTSTART:" + start.UTC().Format("20060102T150405Z")))
		b.WriteString(caldavFold("DTEND:" + end.UTC().Format("20060102T150405Z")))
	}
	b.WriteString(caldavFold("SUMMARY:" + escapeICS(row.Title)))
	if strings.TrimSpace(row.Description) != "" {
		b.WriteString(caldavFold("DESCRIPTION:" + escapeICS(row.Description)))
	}
	if strings.TrimSpace(row.Location) != "" {
		b.WriteString(caldavFold("LOCATION:" + escapeICS(row.Location)))
	}
	if strings.TrimSpace(row.Category) != "" {
		b.WriteString(caldavFold("CATEGORIES:" + escapeICS(row.Category)))
	}
	if strings.TrimSpace(row.RRule) != "" {
		b.WriteString(caldavFold("RRULE:" + strings.TrimSpace(row.RRule)))
	}
	for _, minutes := range decodeReminders(row.ReminderJSON) {
		b.WriteString(caldavFold("BEGIN:VALARM"))
		b.WriteString(caldavFold("ACTION:DISPLAY"))
		b.WriteString(caldavFold("DESCRIPTION:" + escapeICS("Reminder: "+row.Title)))
		if minutes <= 0 {
			b.WriteString(caldavFold("TRIGGER:PT0S"))
		} else {
			b.WriteString(caldavFold(fmt.Sprintf("TRIGGER:-PT%dM", minutes)))
		}
		b.WriteString(caldavFold("END:VALARM"))
	}
	b.WriteString(caldavFold("END:VEVENT"))
	b.WriteString(caldavFold("END:VCALENDAR"))
	return b.String()
}

func remoteFromRow(row eventRow, remoteID, etag, updatedAt string) remoteItem {
	return remoteItem{
		RemoteID:        remoteID,
		UID:             row.UID,
		ETag:            etag,
		UpdatedAt:       updatedAt,
		Title:           row.Title,
		Description:     row.Description,
		Location:        row.Location,
		Category:        row.Category,
		StartAt:         row.StartAt,
		EndAt:           row.EndAt,
		AllDay:          row.AllDay,
		RRule:           row.RRule,
		RRuleUntil:      row.RRuleUntil,
		ReminderMinutes: decodeReminders(row.ReminderJSON),
	}
}

func caldavNewHref(baseURL string, row eventRow, suffix string) string {
	uid := strings.TrimSpace(row.UID)
	if uid == "" {
		uid = randomUID()
	}
	if len(uid) > 180 {
		uid = uid[:180]
	}
	if suffix != "" {
		uid += "-" + suffix
	}
	return baseURL + url.PathEscape(uid) + ".ics"
}

func (p *caldavProvider) create(ctx context.Context, acc CalendarAccount, row eventRow) (remoteItem, error) {
	username, password, err := p.svc.caldavCredentials(acc)
	if err != nil {
		return remoteItem{}, err
	}
	_, baseURL, err := caldavCollectionBase(acc.ServerURL)
	if err != nil {
		return remoteItem{}, err
	}
	target := caldavNewHref(baseURL, row, "")
	body := caldavBuildICS(row)
	status, data, headers, err := caldavRequest(ctx, http.MethodPut, target, body, username, password, map[string]string{
		"Content-Type": "text/calendar; charset=utf-8", "If-None-Match": "*",
	})
	if err == nil && status == http.StatusPreconditionFailed {
		target = caldavNewHref(baseURL, row, fmt.Sprintf("%d", time.Now().UnixNano()))
		status, data, headers, err = caldavRequest(ctx, http.MethodPut, target, body, username, password, map[string]string{
			"Content-Type": "text/calendar; charset=utf-8", "If-None-Match": "*",
		})
	}
	if err != nil {
		return remoteItem{}, err
	}
	if status != http.StatusCreated && status != http.StatusNoContent && status != http.StatusOK {
		return remoteItem{}, caldavStatusError(status, data)
	}
	etag := strings.TrimSpace(headers.Get("ETag"))
	updatedAt := nowRFC()
	if etag == "" {
		if got, getErr := p.getAt(ctx, username, password, target); getErr == nil {
			return got, nil
		}
	}
	return remoteFromRow(row, target, etag, updatedAt), nil
}

func (p *caldavProvider) update(ctx context.Context, acc CalendarAccount, m eventMapping, row eventRow) (remoteItem, error) {
	username, password, err := p.svc.caldavCredentials(acc)
	if err != nil {
		return remoteItem{}, err
	}
	body := caldavBuildICS(row)
	headers := map[string]string{"Content-Type": "text/calendar; charset=utf-8"}
	if strings.TrimSpace(m.RemoteETag) != "" {
		headers["If-Match"] = m.RemoteETag
	}
	status, data, respHeaders, err := caldavRequest(ctx, http.MethodPut, m.RemoteID, body, username, password, headers)
	if err != nil {
		return remoteItem{}, err
	}
	if status == http.StatusPreconditionFailed {
		return remoteItem{}, errRemoteConflict
	}
	if status == http.StatusNotFound || status == http.StatusGone {
		return remoteItem{}, errRemoteNotFound
	}
	if status != http.StatusOK && status != http.StatusCreated && status != http.StatusNoContent {
		return remoteItem{}, caldavStatusError(status, data)
	}
	etag := strings.TrimSpace(respHeaders.Get("ETag"))
	if etag == "" {
		if got, getErr := p.getAt(ctx, username, password, m.RemoteID); getErr == nil {
			return got, nil
		}
	}
	return remoteFromRow(row, m.RemoteID, etag, nowRFC()), nil
}

func (p *caldavProvider) remove(ctx context.Context, acc CalendarAccount, remoteID, etag string) error {
	username, password, err := p.svc.caldavCredentials(acc)
	if err != nil {
		return err
	}
	headers := map[string]string{}
	if strings.TrimSpace(etag) != "" {
		headers["If-Match"] = etag
	}
	status, data, _, err := caldavRequest(ctx, http.MethodDelete, remoteID, "", username, password, headers)
	if err != nil {
		return err
	}
	if status == http.StatusOK || status == http.StatusNoContent {
		return nil
	}
	if status == http.StatusNotFound || status == http.StatusGone {
		return errRemoteNotFound
	}
	if status == http.StatusPreconditionFailed {
		return errRemoteConflict
	}
	return caldavStatusError(status, data)
}

func xmlEscape(raw string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(raw))
	return b.String()
}
