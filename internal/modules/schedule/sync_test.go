package schedule

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"persona/internal/modules"
	"persona/internal/secrets"
	"persona/internal/store"
)

func newSyncEnv(t *testing.T) (*Service, *store.Store, *secrets.Store) {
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
	svc := NewService(st)
	sec := secrets.NewFallback(filepath.Join(dir, "secrets.fallback"))
	svc.SetSecretStore(sec)
	reg := modules.NewRegistry(NewModule(svc))
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	return svc, st, sec
}

type fakeGoogle struct {
	mu           sync.Mutex
	events       map[string]*googleEvent
	deleted      map[string]*googleEvent
	nextID       int
	nextToken    int
	tokenRefresh int
	authHeader   string
}

func newFakeGoogle() *fakeGoogle {
	return &fakeGoogle{
		events:  map[string]*googleEvent{},
		deleted: map[string]*googleEvent{},
	}
}

func (g *fakeGoogle) put(e googleEvent) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.events[e.ID] = &e
}

func (g *fakeGoogle) bump(e *googleEvent) {
	// Caller holds g.mu (HTTP handler); initial fixtures are seeded before
	// requests run.
	g.nextID++
	if e.ID == "" {
		e.ID = fmt.Sprintf("g-%d", g.nextID)
	}
	if e.ICalUID == "" {
		e.ICalUID = e.ID
	}
	if e.Kind == "" {
		e.Kind = "calendar#event"
	}
	e.Status = "confirmed"
	e.ETag = fmt.Sprintf(`"etag-%d"`, g.nextID)
	e.Updated = time.Now().UTC().Format(time.RFC3339Nano)
	g.events[e.ID] = e
}

func (g *fakeGoogle) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.authHeader = r.Header.Get("Authorization")
		if r.URL.Path == "/token" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"access-refreshed","refresh_token":"refresh-1","expires_in":3600,"token_type":"Bearer"}`)
			g.tokenRefresh++
			return
		}
		if r.URL.Path == "/revoke" {
			_, _ = io.WriteString(w, "ok")
			return
		}
		if r.URL.Path == "/userinfo" {
			_, _ = io.WriteString(w, `{"email":"user@example.com"}`)
			return
		}
		if r.URL.Path == "/calendar/v3/users/me/calendarList" {
			_, _ = io.WriteString(w, `{"items":[{"id":"primary","summary":"Primary","primary":true,"backgroundColor":"#2856b8"},{"id":"team@group.calendar.google.com","summary":"Team","backgroundColor":"#0f7a7a"}]}`)
			return
		}
		const prefix = "/calendar/v3/calendars/primary/events"
		if !strings.HasPrefix(r.URL.Path, prefix) {
			http.NotFound(w, r)
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, prefix)
		if rest == "" {
			switch r.Method {
			case http.MethodGet:
				params := r.URL.Query()
				if params.Get("syncToken") == "stale" {
					w.WriteHeader(http.StatusGone)
					_, _ = io.WriteString(w, `{"error":{"code":410,"message":"stale sync token"}}`)
					return
				}
				g.nextToken++
				all := []googleEvent{}
				if params.Get("showDeleted") == "true" {
					for _, e := range g.deleted {
						all = append(all, *e)
					}
				}
				for _, e := range g.events {
					all = append(all, *e)
				}
				resp := map[string]any{"items": all, "nextSyncToken": fmt.Sprintf("tok-%d", g.nextToken)}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(resp)
			case http.MethodPost:
				var ev googleEvent
				if err := json.NewDecoder(r.Body).Decode(&ev); err != nil {
					http.Error(w, "bad json", http.StatusBadRequest)
					return
				}
				g.bump(&ev)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_ = json.NewEncoder(w).Encode(ev)
			default:
				http.Error(w, "method", http.StatusMethodNotAllowed)
			}
			return
		}
		id := strings.TrimPrefix(rest, "/")
		switch r.Method {
		case http.MethodGet:
			e, ok := g.events[id]
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(e)
		case http.MethodPut:
			cur, ok := g.events[id]
			if !ok {
				http.NotFound(w, r)
				return
			}
			if im := r.Header.Get("If-Match"); im != "" && im != cur.ETag {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			var ev googleEvent
			if err := json.NewDecoder(r.Body).Decode(&ev); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			ev.ID = id
			ev.ICalUID = cur.ICalUID
			g.bump(&ev)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(ev)
		case http.MethodDelete:
			cur, ok := g.events[id]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if im := r.Header.Get("If-Match"); im != "" && im != cur.ETag {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			delete(g.events, id)
			cancelled := *cur
			cancelled.Status = "cancelled"
			g.deleted[id] = &cancelled
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "method", http.StatusMethodNotAllowed)
		}
	})
}

func googleRemoteEvent(id, title, start, end, updated string) googleEvent {
	e := googleEvent{ID: id, ICalUID: id, ETag: `"etag-` + id + `"`, Status: "confirmed", Summary: title, Description: "Remote notes", Location: "Room 1", Updated: updated}
	e.Start.DateTime = start
	e.End.DateTime = end
	e.Reminders.Overrides = []struct {
		Method  string `json:"method"`
		Minutes int    `json:"minutes"`
	}{{Method: "popup", Minutes: 15}}
	return e
}

func TestGoogleTwoWaySync(t *testing.T) {
	svc, st, sec := newSyncEnv(t)
	fake := newFakeGoogle()
	fake.events["remote-1"] = func() *googleEvent {
		e := googleRemoteEvent("remote-1", "Remote kickoff", "2026-12-20T09:00:00Z", "2026-12-20T10:00:00Z", "2026-12-19T10:00:00Z")
		return &e
	}()
	fake.events["remote-2"] = func() *googleEvent {
		e := googleEvent{ID: "remote-2", ICalUID: "remote-2", ETag: `"etag-remote-2"`, Status: "confirmed", Summary: "Holiday", Updated: "2026-12-19T10:00:00Z"}
		e.Start.Date = "2026-12-24"
		e.End.Date = "2026-12-26"
		return &e
	}()
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	oldBase, oldToken := googleCalendarAPIBase, googleTokenEndpoint
	googleCalendarAPIBase, googleTokenEndpoint = srv.URL+"/calendar/v3", srv.URL+"/token"
	t.Cleanup(func() { googleCalendarAPIBase, googleTokenEndpoint = oldBase, oldToken })

	if err := svc.SaveGoogleOAuthClient("client-1", "secret-1"); err != nil {
		t.Fatal(err)
	}
	_ = sec
	if err := svc.saveGoogleToken(googleToken{AccessToken: "access-1", RefreshToken: "refresh-1", ExpiresAt: time.Now().Add(time.Hour).Unix(), Email: "user@example.com"}); err != nil {
		t.Fatal(err)
	}
	stg := svc.GoogleOAuthStatus()
	if !stg.ClientConfigured || !stg.Connected || stg.Email != "user@example.com" {
		t.Fatalf("status = %+v", stg)
	}
	choices, err := svc.GoogleCalendarList()
	if err != nil || len(choices) != 2 || !choices[0].Primary {
		t.Fatalf("choices = %+v err=%v", choices, err)
	}

	acc, err := svc.CreateCalendarAccount(CalendarAccountInput{
		Provider: providerGoogle, Name: "Work", CalendarID: "primary", Color: "#2856b8", SyncEnabled: true, RefreshMinutes: 15,
	})
	if err != nil {
		t.Fatal(err)
	}
	if acc.BookID <= 0 || !acc.Connected || acc.Provider != providerGoogle || acc.SyncToken == "" || acc.LastError != "" {
		t.Fatalf("account = %+v", acc)
	}
	book, err := svc.getBook(acc.BookID)
	if err != nil || book.Kind != "google" || book.AccountID != acc.ID || book.EventCount != 2 {
		t.Fatalf("book = %+v err=%v", book, err)
	}
	rows, err := svc.listBookRows(acc.BookID)
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows = %+v err=%v", rows, err)
	}
	holiday := findRowByTitle(rows, "Holiday")
	if holiday == nil || !holiday.AllDay || holiday.StartAt != localRFC(2026, 12, 24, 0, 0) || holiday.EndAt != localRFC(2026, 12, 26, 0, 0) {
		t.Fatalf("all-day remote mapping wrong: %+v", holiday)
	}
	kickoff := findRowByTitle(rows, "Remote kickoff")
	if kickoff == nil || kickoff.Description != "Remote notes" || kickoff.Location != "Room 1" || len(decodeReminders(kickoff.ReminderJSON)) != 1 {
		t.Fatalf("remote event mapping wrong: %+v", kickoff)
	}

	// Local edit pushes remotely.
	in := svc.rowToEventInput(*kickoff)
	in.Title = "Local renamed kickoff"
	in.Location = "Room 2"
	if _, err := svc.UpdateEvent(in); err != nil {
		t.Fatal(err)
	}
	sum, err := svc.SyncCalendarAccount(acc.ID)
	if err != nil || sum.Pushed != 1 || sum.Pulled != 0 || sum.Error != "" {
		t.Fatalf("push sync = %+v err=%v", sum, err)
	}
	fake.mu.Lock()
	remote := fake.events["remote-1"]
	fake.mu.Unlock()
	if remote == nil || remote.Summary != "Local renamed kickoff" || remote.Location != "Room 2" {
		t.Fatalf("remote not updated: %+v", remote)
	}

	// Remote edit pulls locally without conflict.
	fake.mu.Lock()
	remote = fake.events["remote-1"]
	remote.Summary = "Remote renamed again"
	remote.ETag = `"etag-remote-new"`
	remote.Updated = time.Now().UTC().Format(time.RFC3339)
	fake.mu.Unlock()
	sum, err = svc.SyncCalendarAccount(acc.ID)
	if err != nil || sum.Pulled != 1 || sum.Conflicts != 0 {
		t.Fatalf("pull sync = %+v err=%v", sum, err)
	}
	row, err := svc.getEventRow(kickoff.ID)
	if err != nil || row.Title != "Remote renamed again" || row.Source != providerGoogle {
		t.Fatalf("local not updated: %+v err=%v", row, err)
	}

	// Conflict: both edited, remote newer wins.
	in = svc.rowToEventInput(row)
	in.Title = "Local conflict edit"
	if _, err := svc.UpdateEvent(in); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	remote = fake.events["remote-1"]
	remote.Summary = "Remote conflict winner"
	remote.ETag = `"etag-conflict"`
	remote.Updated = "2030-01-01T00:00:00Z"
	fake.mu.Unlock()
	sum, err = svc.SyncCalendarAccount(acc.ID)
	if err != nil || sum.Conflicts != 1 || len(sum.ConflictTitles) != 1 || sum.Pulled != 1 {
		t.Fatalf("conflict sync = %+v err=%v", sum, err)
	}
	row, _ = svc.getEventRow(kickoff.ID)
	if row.Title != "Remote conflict winner" {
		t.Fatalf("remote newer should win: %+v", row)
	}

	// Conflict: both edited, local newer wins and pushes.
	in = svc.rowToEventInput(row)
	in.Title = "Local conflict winner"
	if _, err := svc.UpdateEvent(in); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	remote = fake.events["remote-1"]
	remote.Summary = "Old remote edit"
	remote.ETag = `"etag-old-remote"`
	remote.Updated = "2020-01-01T00:00:00Z"
	fake.mu.Unlock()
	sum, err = svc.SyncCalendarAccount(acc.ID)
	if err != nil || sum.Conflicts != 1 || sum.Pushed != 1 {
		t.Fatalf("local-wins conflict sync = %+v err=%v", sum, err)
	}
	fake.mu.Lock()
	remote = fake.events["remote-1"]
	fake.mu.Unlock()
	if remote.Summary != "Local conflict winner" {
		t.Fatalf("local newer should push: %+v", remote)
	}
	row, _ = svc.getEventRow(kickoff.ID)

	// Local create in synced book pushes to Google.
	created, err := svc.CreateEvent(EventInput{
		BookID: acc.BookID, Title: "New local meeting", Description: "Created offline",
		StartAt: localRFC(2026, 12, 27, 14, 0), EndAt: localRFC(2026, 12, 27, 15, 0),
		ReminderMinutes: []int{10},
	})
	if err != nil {
		t.Fatal(err)
	}
	sum, err = svc.SyncCalendarAccount(acc.ID)
	if err != nil || sum.Pushed != 1 {
		t.Fatalf("local create push = %+v err=%v", sum, err)
	}
	createdRow, _ := svc.getEventRow(created.ID)
	if createdRow.Source != providerGoogle {
		t.Fatalf("created source = %s", createdRow.Source)
	}
	var mapRemote string
	_ = st.DB().QueryRow(`SELECT remote_id FROM calendar_event_map WHERE account_id = ? AND event_id = ?`, acc.ID, created.ID).Scan(&mapRemote)
	if mapRemote == "" {
		t.Fatal("created event has no remote mapping")
	}
	fake.mu.Lock()
	remoteCreated := fake.events[mapRemote]
	fake.mu.Unlock()
	if remoteCreated == nil || remoteCreated.Summary != "New local meeting" {
		t.Fatalf("global remote create missing: %+v", remoteCreated)
	}

	// Local delete removes remote and mapping.
	if err := svc.DeleteEvent(created.ID); err != nil {
		t.Fatal(err)
	}
	sum, err = svc.SyncCalendarAccount(acc.ID)
	if err != nil || sum.DeletedRemote != 1 {
		t.Fatalf("local delete sync = %+v err=%v", sum, err)
	}
	fake.mu.Lock()
	_, stillThere := fake.events[mapRemote]
	fake.mu.Unlock()
	if stillThere {
		t.Fatal("remote event still exists after local delete")
	}
	var mappingCount int
	_ = st.DB().QueryRow(`SELECT COUNT(*) FROM calendar_event_map WHERE account_id = ? AND event_id = ?`, acc.ID, created.ID).Scan(&mappingCount)
	if mappingCount != 0 {
		t.Fatalf("mapping not removed: %d", mappingCount)
	}

	// Remote delete removes local event.
	fake.mu.Lock()
	remote = fake.events["remote-2"]
	delete(fake.events, "remote-2")
	cancelled := *remote
	cancelled.Status = "cancelled"
	fake.deleted["remote-2"] = &cancelled
	fake.mu.Unlock()
	sum, err = svc.SyncCalendarAccount(acc.ID)
	if err != nil || sum.DeletedLocal != 1 {
		t.Fatalf("remote delete sync = %+v err=%v", sum, err)
	}
	if _, err := svc.getEventRow(holiday.ID); err == nil {
		t.Fatal("remote-deleted event still exists locally")
	}

	// Expired Google sync token (410) falls back to a full sync cleanly.
	if _, err := st.DB().Exec(`UPDATE calendar_accounts SET sync_token = 'stale' WHERE id = ?`, acc.ID); err != nil {
		t.Fatal(err)
	}
	sum, err = svc.SyncCalendarAccount(acc.ID)
	if err != nil || sum.Error != "" {
		t.Fatalf("stale token sync = %+v err=%v", sum, err)
	}
	latest, _ := svc.getAccount(acc.ID)
	if latest.SyncToken == "" || latest.SyncToken == "stale" {
		t.Fatalf("stale token not replaced: %+v", latest)
	}

	// Access token refresh path.
	if err := svc.saveGoogleToken(googleToken{AccessToken: "expired", RefreshToken: "refresh-1", ExpiresAt: 1, Email: "user@example.com"}); err != nil {
		t.Fatal(err)
	}
	sum, err = svc.SyncCalendarAccount(acc.ID)
	if err != nil {
		t.Fatalf("refresh sync = %+v err=%v", sum, err)
	}
	tok, _ := svc.getGoogleToken(true)
	if tok.AccessToken != "access-refreshed" || tok.RefreshToken != "refresh-1" {
		t.Fatalf("token not refreshed: %+v", tok)
	}
	fake.mu.Lock()
	auth := fake.authHeader
	fake.mu.Unlock()
	if auth != "Bearer access-refreshed" {
		t.Fatalf("auth header = %q", auth)
	}

	// Secret blobs never contain plaintext tokens in the DB.
	var secretDB int
	_ = st.DB().QueryRow(`SELECT COUNT(*) FROM calendar_accounts WHERE last_error LIKE '%refresh-1%' OR sync_token LIKE '%access-%'`).Scan(&secretDB)
	if secretDB != 0 {
		t.Fatal("secret material leaked into account table")
	}

	// Account delete with keepBook converts the book to a normal local one.
	if err := svc.DeleteCalendarAccount(acc.ID, false); err != nil {
		t.Fatal(err)
	}
	book, err = svc.getBook(acc.BookID)
	if err != nil || book.Kind != "local" || book.AccountID != 0 {
		t.Fatalf("kept book = %+v err=%v", book, err)
	}
	row, err = svc.getEventRow(kickoff.ID)
	if err != nil || row.Source != "local" {
		t.Fatalf("kept event = %+v err=%v", row, err)
	}
}

func TestGoogleOAuthCredentialsAndDisconnect(t *testing.T) {
	svc, _, sec := newSyncEnv(t)
	if _, _, err := svc.googleAuthConfig(); err == nil {
		t.Fatal("expected missing client error")
	}
	if err := svc.SaveGoogleOAuthClient("client-1", "secret-1"); err != nil {
		t.Fatal(err)
	}
	// Empty secret keeps the saved one.
	if err := svc.SaveGoogleOAuthClient("client-1", ""); err != nil {
		t.Fatal(err)
	}
	id, secret, err := svc.googleAuthConfig()
	if err != nil || id != "client-1" || secret != "secret-1" {
		t.Fatalf("config = %q %q err=%v", id, secret, err)
	}
	if err := svc.saveGoogleToken(googleToken{AccessToken: "a", RefreshToken: "r"}); err != nil {
		t.Fatal(err)
	}
	revoked := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/revoke" {
			revoked = true
		}
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()
	oldRevoke := googleRevokeEndpoint
	googleRevokeEndpoint = srv.URL + "/revoke"
	t.Cleanup(func() { googleRevokeEndpoint = oldRevoke })
	if err := svc.DisconnectGoogle(); err != nil {
		t.Fatal(err)
	}
	if !revoked {
		t.Fatal("revoke endpoint not called")
	}
	if tok, _ := sec.Get(secretGoogleOAuth); tok != "" {
		t.Fatal("oauth token still stored after disconnect")
	}
	if err := svc.ClearGoogleOAuthClient(); err != nil {
		t.Fatal(err)
	}
	if cid, _ := sec.Get(secretGoogleClientID); cid != "" {
		t.Fatal("client id still stored after clear")
	}
}

func TestGoogleOAuthFlow(t *testing.T) {
	svc, _, sec := newSyncEnv(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	var gotForm url.Values
	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_ = r.ParseForm()
			gotForm = r.PostForm
			_, _ = io.WriteString(w, `{"access_token":"oauth-access","refresh_token":"oauth-refresh","expires_in":3600,"token_type":"Bearer","scope":"openid email calendar"}`)
		case "/userinfo":
			if r.Header.Get("Authorization") != "Bearer oauth-access" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			_, _ = io.WriteString(w, `{"email":"oauth@example.com"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer oauthSrv.Close()
	oldToken, oldInfo, oldRedirect := googleTokenEndpoint, googleUserInfoEndpoint, googleOAuthRedirectURI
	googleTokenEndpoint, googleUserInfoEndpoint = oauthSrv.URL+"/token", oauthSrv.URL+"/userinfo"
	googleOAuthRedirectURI = "http://" + addr + "/oauth/google/callback"
	t.Cleanup(func() {
		svc.CancelGoogleOAuth()
		googleTokenEndpoint, googleUserInfoEndpoint, googleOAuthRedirectURI = oldToken, oldInfo, oldRedirect
	})
	if err := svc.SaveGoogleOAuthClient("client-1", "secret-1"); err != nil {
		t.Fatal(err)
	}
	start, err := svc.BeginGoogleOAuth()
	if err != nil {
		t.Fatal(err)
	}
	authURL, err := url.Parse(start.AuthURL)
	if err != nil {
		t.Fatal(err)
	}
	q := authURL.Query()
	if q.Get("client_id") != "client-1" || q.Get("redirect_uri") != googleOAuthRedirectURI || q.Get("response_type") != "code" ||
		q.Get("access_type") != "offline" || q.Get("prompt") != "consent" || !strings.Contains(q.Get("scope"), "auth/calendar") ||
		q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("state") == "" {
		t.Fatalf("unexpected auth URL: %s", start.AuthURL)
	}
	// Wrong state is rejected and clears pending.
	resp, err := http.Get("http://" + addr + "/oauth/google/callback?state=wrong&code=abc")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("wrong state status = %d", resp.StatusCode)
	}
	st := svc.GoogleOAuthStatus()
	if st.Pending || st.Error == "" || st.Connected {
		t.Fatalf("status after wrong state = %+v", st)
	}
	if st.RedirectURI != googleOAuthRedirectURI {
		t.Fatalf("redirect URI = %q", st.RedirectURI)
	}
	// Real callback exchanges the code with PKCE and stores the token.
	start, err = svc.BeginGoogleOAuth()
	if err != nil {
		t.Fatal(err)
	}
	state := mustParseURL(t, start.AuthURL).Query().Get("state")
	resp, err = http.Get("http://" + addr + "/oauth/google/callback?state=" + url.QueryEscape(state) + "&code=test-code")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("callback status = %d", resp.StatusCode)
	}
	if gotForm.Get("code") != "test-code" || gotForm.Get("grant_type") != "authorization_code" ||
		gotForm.Get("client_secret") != "secret-1" || gotForm.Get("redirect_uri") != googleOAuthRedirectURI || gotForm.Get("code_verifier") == "" {
		t.Fatalf("token exchange form = %v", gotForm)
	}
	st = svc.GoogleOAuthStatus()
	if st.Pending || st.Error != "" || !st.Connected || !st.Authorized || st.Email != "oauth@example.com" {
		t.Fatalf("status after callback = %+v", st)
	}
	tok, err := svc.getGoogleToken(true)
	if err != nil || tok.AccessToken != "oauth-access" || tok.RefreshToken != "oauth-refresh" || tok.Email != "oauth@example.com" {
		t.Fatalf("stored token = %+v err=%v", tok, err)
	}
	if raw, _ := sec.Get(secretGoogleOAuth); strings.Contains(raw, "secret-1") {
		t.Fatal("client secret leaked into oauth token secret")
	}
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func findRowByTitle(rows []eventRow, title string) *eventRow {
	for i := range rows {
		if rows[i].Title == title {
			return &rows[i]
		}
	}
	return nil
}

type fakeCalDAV struct {
	mu              sync.Mutex
	events          map[string]*fakeDAVEvent
	deleted         map[string]bool
	etagN           int
	tokenN          int
	unsupportedSync bool
	user            string
	pass            string
}

type fakeDAVEvent struct {
	etag    string
	lastmod time.Time
	data    string
}

func (f *fakeCalDAV) setEvent(path, data string, lastmod time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.etagN++
	f.events[path] = &fakeDAVEvent{etag: fmt.Sprintf(`"dav-%d"`, f.etagN), lastmod: lastmod, data: data}
	delete(f.deleted, path)
}

func caldavXMLResponse(href, etag, statusLine string) string {
	escHref := xmlEscape(href)
	if etag == "" {
		return `<d:response><d:href>` + escHref + `</d:href><d:status>` + statusLine + `</d:status></d:response>`
	}
	return `<d:response><d:href>` + escHref + `</d:href><d:propstat><d:prop><d:getetag>` + xmlEscape(etag) + `</d:getetag></d:prop><d:status>` + statusLine + `</d:status></d:propstat></d:response>`
}

func (f *fakeCalDAV) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != f.user || pass != f.pass {
			w.Header().Set("WWW-Authenticate", `Basic realm="CalDAV"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		path := r.URL.Path
		if r.Method == "PROPFIND" && path == "/dav/" {
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = io.WriteString(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:"><d:response><d:href>/dav/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype><d:current-user-principal><d:href>/dav/principals/alice/</d:href></d:current-user-principal></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>`)
			return
		}
		if r.Method == "PROPFIND" && path == "/dav/principals/alice/" {
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = io.WriteString(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav"><d:response><d:href>/dav/principals/alice/</d:href><d:propstat><d:prop><d:calendar-home-set><d:href>/dav/calendars/alice/</d:href></d:calendar-home-set></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>`)
			return
		}
		if r.Method == "PROPFIND" && path == "/dav/calendars/alice/" {
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = io.WriteString(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav">`+
				`<d:response><d:href>/dav/calendars/alice/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype><d:displayname>Home</d:displayname></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`+
				`<d:response><d:href>/dav/calendars/alice/work/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/><c:calendar/></d:resourcetype><d:displayname>Work</d:displayname></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`+
				`<d:response><d:href>/dav/calendars/alice/reminders/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/><c:calendar/></d:resourcetype><d:displayname></d:displayname></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`+
				`</d:multistatus>`)
			return
		}
		const collectionPath = "/dav/calendars/alice/work/"
		if path == collectionPath && (r.Method == "REPORT" || r.Method == "PROPFIND") {
			body, _ := io.ReadAll(r.Body)
			text := string(body)
			report := r.Method == "REPORT"
			if report && strings.Contains(text, "sync-collection") {
				if f.unsupportedSync {
					http.Error(w, "sync-collection unsupported", http.StatusNotImplemented)
					return
				}
				token := ""
				if i := strings.Index(text, "<d:sync-token>"); i >= 0 {
					rest := text[i+len("<d:sync-token>"):]
					if j := strings.Index(rest, "</d:sync-token>"); j >= 0 {
						token = rest[:j]
					}
				}
				if strings.Contains(token, "invalid") {
					http.Error(w, "invalid token", http.StatusForbidden)
					return
				}
				f.tokenN++
				var b strings.Builder
				b.WriteString(`<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav">`)
				for k, ev := range f.events {
					b.WriteString(caldavXMLResponse(k, ev.etag, "HTTP/1.1 200 OK"))
				}
				for k := range f.deleted {
					b.WriteString(caldavXMLResponse(k, "", "HTTP/1.1 404 Not Found"))
				}
				fmt.Fprintf(&b, `<d:sync-token>tok-%d</d:sync-token></d:multistatus>`, f.tokenN)
				w.Header().Set("Content-Type", "application/xml")
				w.WriteHeader(http.StatusMultiStatus)
				_, _ = io.WriteString(w, b.String())
				return
			}
			// Legacy PROPFIND calendar listing.
			var b strings.Builder
			b.WriteString(`<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav">`)
			for k, ev := range f.events {
				b.WriteString(caldavXMLResponse(k, ev.etag, "HTTP/1.1 200 OK"))
			}
			b.WriteString(`</d:multistatus>`)
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = io.WriteString(w, b.String())
			return
		}
		if strings.HasPrefix(path, collectionPath) {
			f.handleEvent(w, r, path)
			return
		}
		http.NotFound(w, r)
	})
}

func (f *fakeCalDAV) handleEvent(w http.ResponseWriter, r *http.Request, path string) {
	ev, exists := f.events[path]
	if r.Method == http.MethodGet {
		if !exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("ETag", ev.etag)
		w.Header().Set("Last-Modified", ev.lastmod.UTC().Format(http.TimeFormat))
		w.Header().Set("Content-Type", "text/calendar")
		_, _ = io.WriteString(w, ev.data)
		return
	}
	if r.Method == http.MethodPut {
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("If-None-Match") == "*" && exists {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		if im := r.Header.Get("If-Match"); im != "" && (!exists || im != ev.etag) {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		f.etagN++
		newEv := &fakeDAVEvent{etag: fmt.Sprintf(`"dav-%d"`, f.etagN), lastmod: time.Now().UTC(), data: string(body)}
		f.events[path] = newEv
		delete(f.deleted, path)
		w.Header().Set("ETag", newEv.etag)
		w.Header().Set("Last-Modified", newEv.lastmod.Format(http.TimeFormat))
		if exists {
			w.WriteHeader(http.StatusNoContent)
		} else {
			w.WriteHeader(http.StatusCreated)
		}
		return
	}
	if r.Method == http.MethodDelete {
		if !exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if im := r.Header.Get("If-Match"); im != "" && im != ev.etag {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		delete(f.events, path)
		f.deleted[path] = true
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Error(w, "method", http.StatusMethodNotAllowed)
}

func caldavICS(uid, title, desc, loc, category, start, end string, reminder int) string {
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\nBEGIN:VEVENT\r\n")
	fmt.Fprintf(&b, "UID:%s\r\nSUMMARY:%s\r\nDESCRIPTION:%s\r\nLOCATION:%s\r\nCATEGORIES:%s\r\n", uid, title, desc, loc, category)
	fmt.Fprintf(&b, "DTSTART:%s\r\nDTEND:%s\r\n", start, end)
	if reminder >= 0 {
		fmt.Fprintf(&b, "BEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:-PT%dM\r\nEND:VALARM\r\n", reminder)
	}
	b.WriteString("END:VEVENT\r\nEND:VCALENDAR\r\n")
	return b.String()
}

func TestCalDAVDiscoveryAndTwoWaySync(t *testing.T) {
	svc, st, sec := newSyncEnv(t)
	fake := &fakeCalDAV{
		events:  map[string]*fakeDAVEvent{},
		deleted: map[string]bool{},
		user:    "alice",
		pass:    "app-pass",
	}
	fake.setEvent("/dav/calendars/alice/work/remote-1.ics",
		caldavICS("remote-ics-1", "Remote planning", "CalDAV notes", "Office", "Work", "20261221T090000Z", "20261221T100000Z", 30),
		time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC))
	allDayICS := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:remote-all-day\r\nSUMMARY:Offsite\r\nDTSTART;VALUE=DATE:20261224\r\nDTEND;VALUE=DATE:20261226\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	fake.setEvent("/dav/calendars/alice/work/all-day.ics", allDayICS, time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC))
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()

	choices, err := svc.DiscoverCalDAV(srv.URL+"/dav/", "alice", "app-pass")
	if err != nil || len(choices) != 2 || choices[0].Name != "Work" || choices[0].URL != srv.URL+"/dav/calendars/alice/work/" || choices[1].Name != "reminders" {
		t.Fatalf("discovery = %+v err=%v", choices, err)
	}
	if _, err := svc.DiscoverCalDAV(srv.URL+"/dav/", "alice", "wrong"); err == nil {
		t.Fatal("expected auth error in discovery")
	}
	badAcc, badErr := svc.CreateCalendarAccount(CalendarAccountInput{
		Provider: providerCalDAV, Name: "Bad", ServerURL: srv.URL + "/dav/calendars/alice/work/", Username: "alice", Password: "wrong",
		SyncEnabled: true, RefreshMinutes: 15,
	})
	if badErr != nil {
		t.Fatalf("bad credentials should create a saved account with sync error: %v", badErr)
	}
	if badAcc.LastError == "" {
		t.Fatalf("bad credentials should record sync error: %+v", badAcc)
	}
	if err := svc.DeleteCalendarAccount(badAcc.ID, true); err != nil {
		t.Fatal(err)
	}

	acc, err := svc.CreateCalendarAccount(CalendarAccountInput{
		Provider: providerCalDAV, Name: "Work CalDAV", ServerURL: srv.URL + "/dav/calendars/alice/work/",
		Username: "alice", Password: "app-pass", Color: "#0f7a7a", SyncEnabled: true, RefreshMinutes: 15,
	})
	if err != nil {
		t.Fatal(err)
	}
	if acc.Provider != providerCalDAV || acc.BookID <= 0 || !acc.Connected || !acc.PasswordConfigured || acc.LastError != "" || acc.DeltaToken == "" {
		t.Fatalf("account = %+v", acc)
	}
	pass, _ := sec.Get(calendarPasswordSecret(acc.ID))
	if pass != "app-pass" {
		t.Fatalf("password not stored in secrets: %q", pass)
	}
	var dbLeak int
	_ = st.DB().QueryRow(`SELECT COUNT(*) FROM calendar_accounts WHERE server_url LIKE '%app-pass%' OR username LIKE '%app-pass%'`).Scan(&dbLeak)
	if dbLeak != 0 {
		t.Fatal("CalDAV password leaked into calendar_accounts")
	}
	book, err := svc.getBook(acc.BookID)
	if err != nil || book.Kind != providerCalDAV || book.AccountID != acc.ID || book.EventCount != 2 {
		t.Fatalf("book = %+v err=%v", book, err)
	}
	rows, err := svc.listBookRows(acc.BookID)
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows = %+v err=%v", rows, err)
	}
	planning := findRowByTitle(rows, "Remote planning")
	if planning == nil || planning.Location != "Office" || planning.Category != "Work" || planning.Source != providerCalDAV || len(decodeReminders(planning.ReminderJSON)) != 1 {
		t.Fatalf("remote planning event = %+v", planning)
	}
	offsite := findRowByTitle(rows, "Offsite")
	if offsite == nil || !offsite.AllDay || offsite.StartAt != localRFC(2026, 12, 24, 0, 0) || offsite.EndAt != localRFC(2026, 12, 26, 0, 0) {
		t.Fatalf("remote all-day event = %+v", offsite)
	}

	// Local edit pushes via PUT with If-Match.
	in := svc.rowToEventInput(*planning)
	in.Title = "Local moved planning"
	in.Location = "Room 9"
	if _, err := svc.UpdateEvent(in); err != nil {
		t.Fatal(err)
	}
	sum, err := svc.SyncCalendarAccount(acc.ID)
	if err != nil || sum.Pushed != 1 || sum.Pulled != 0 {
		t.Fatalf("push sync = %+v err=%v", sum, err)
	}
	fake.mu.Lock()
	remoteData := fake.events["/dav/calendars/alice/work/remote-1.ics"].data
	fake.mu.Unlock()
	if !strings.Contains(remoteData, "SUMMARY:Local moved planning") || !strings.Contains(remoteData, "LOCATION:Room 9") {
		t.Fatalf("remote ICS not updated:\n%s", remoteData)
	}

	// Remote edit pulls locally.
	fake.setEvent("/dav/calendars/alice/work/remote-1.ics",
		caldavICS("remote-ics-1", "Remote pushed again", "Updated remotely", "Office", "Work", "20261221T090000Z", "20261221T110000Z", 10),
		time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	sum, err = svc.SyncCalendarAccount(acc.ID)
	if err != nil || sum.Pulled != 1 || sum.Conflicts != 0 {
		t.Fatalf("pull sync = %+v err=%v", sum, err)
	}
	row, _ := svc.getEventRow(planning.ID)
	if row.Title != "Remote pushed again" || row.Location != "Office" {
		t.Fatalf("local not updated: %+v", row)
	}

	// Conflict: remote newer wins.
	in = svc.rowToEventInput(row)
	in.Title = "Local conflict edit"
	if _, err := svc.UpdateEvent(in); err != nil {
		t.Fatal(err)
	}
	fake.setEvent("/dav/calendars/alice/work/remote-1.ics",
		caldavICS("remote-ics-1", "Remote conflict winner", "Remote", "Office", "Work", "20261221T090000Z", "20261221T110000Z", 10),
		time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	sum, err = svc.SyncCalendarAccount(acc.ID)
	if err != nil || sum.Conflicts != 1 || sum.Pulled != 1 || len(sum.ConflictTitles) != 1 {
		t.Fatalf("conflict remote-wins = %+v err=%v", sum, err)
	}
	row, _ = svc.getEventRow(planning.ID)
	if row.Title != "Remote conflict winner" {
		t.Fatalf("remote newer should win: %+v", row)
	}

	// Conflict: local newer wins and pushes with the latest remote ETag.
	in = svc.rowToEventInput(row)
	in.Title = "Local conflict winner"
	if _, err := svc.UpdateEvent(in); err != nil {
		t.Fatal(err)
	}
	fake.setEvent("/dav/calendars/alice/work/remote-1.ics",
		caldavICS("remote-ics-1", "Old remote edit", "Remote", "Office", "Work", "20261221T090000Z", "20261221T110000Z", 10),
		time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
	sum, err = svc.SyncCalendarAccount(acc.ID)
	if err != nil || sum.Conflicts != 1 || sum.Pushed != 1 {
		t.Fatalf("local-wins conflict = %+v err=%v", sum, err)
	}
	fake.mu.Lock()
	remoteData = fake.events["/dav/calendars/alice/work/remote-1.ics"].data
	fake.mu.Unlock()
	if !strings.Contains(remoteData, "SUMMARY:Local conflict winner") {
		t.Fatalf("local newer should push:\n%s", remoteData)
	}
	row, _ = svc.getEventRow(planning.ID)

	// Local create in synced book pushes as new CalDAV resource.
	created, err := svc.CreateEvent(EventInput{
		BookID: acc.BookID, Title: "New CalDAV event", Description: "Offline created", Category: "Personal",
		StartAt: localRFC(2026, 12, 28, 9, 30), EndAt: localRFC(2026, 12, 28, 10, 15), ReminderMinutes: []int{5},
	})
	if err != nil {
		t.Fatal(err)
	}
	sum, err = svc.SyncCalendarAccount(acc.ID)
	if err != nil || sum.Pushed != 1 {
		t.Fatalf("local create sync = %+v err=%v", sum, err)
	}
	var remoteCreated string
	if err := st.DB().QueryRow(`SELECT remote_id FROM calendar_event_map WHERE account_id = ? AND event_id = ?`, acc.ID, created.ID).Scan(&remoteCreated); err != nil || remoteCreated == "" {
		t.Fatalf("created remote mapping missing: %q err=%v", remoteCreated, err)
	}
	fake.mu.Lock()
	var createdPath string
	for k, ev := range fake.events {
		if strings.Contains(ev.data, "SUMMARY:New CalDAV event") {
			createdPath = k
		}
	}
	fake.mu.Unlock()
	if createdPath == "" {
		t.Fatal("new local event was not PUT to CalDAV")
	}
	// Local delete removes remote resource.
	if err := svc.DeleteEvent(created.ID); err != nil {
		t.Fatal(err)
	}
	sum, err = svc.SyncCalendarAccount(acc.ID)
	if err != nil || sum.DeletedRemote != 1 {
		t.Fatalf("local delete sync = %+v err=%v", sum, err)
	}
	fake.mu.Lock()
	_, stillThere := fake.events[createdPath]
	fake.mu.Unlock()
	if stillThere {
		t.Fatal("CalDAV resource still exists after local delete")
	}

	// Remote delete removes local event.
	fake.mu.Lock()
	delete(fake.events, "/dav/calendars/alice/work/all-day.ics")
	fake.deleted["/dav/calendars/alice/work/all-day.ics"] = true
	fake.mu.Unlock()
	sum, err = svc.SyncCalendarAccount(acc.ID)
	if err != nil || sum.DeletedLocal != 1 {
		t.Fatalf("remote delete sync = %+v err=%v", sum, err)
	}
	if _, err := svc.getEventRow(offsite.ID); err == nil {
		t.Fatal("remote-deleted CalDAV event still exists locally")
	}

	// Invalid sync token falls back to a full initial sync.
	if _, err := st.DB().Exec(`UPDATE calendar_accounts SET delta_token = 'invalid-token' WHERE id = ?`, acc.ID); err != nil {
		t.Fatal(err)
	}
	sum, err = svc.SyncCalendarAccount(acc.ID)
	if err != nil || sum.Error != "" {
		t.Fatalf("invalid delta token sync = %+v err=%v", sum, err)
	}
	latest, _ := svc.getAccount(acc.ID)
	if latest.DeltaToken == "" || latest.DeltaToken == "invalid-token" {
		t.Fatalf("delta token not refreshed: %+v", latest)
	}

	// Server without RFC 6578 sync-collection falls back to PROPFIND listing.
	fake.mu.Lock()
	fake.unsupportedSync = true
	fake.mu.Unlock()
	if _, err := st.DB().Exec(`UPDATE calendar_accounts SET delta_token = '' WHERE id = ?`, acc.ID); err != nil {
		t.Fatal(err)
	}
	sum, err = svc.SyncCalendarAccount(acc.ID)
	if err != nil || sum.Error != "" {
		t.Fatalf("legacy listing sync = %+v err=%v", sum, err)
	}

	// Update account details and rotate password secret.
	newPass := "new-app-pass"
	fake.mu.Lock()
	fake.pass = newPass
	fake.mu.Unlock()
	updated, err := svc.UpdateCalendarAccount(CalendarAccountUpdateInput{ID: acc.ID, Name: "Renamed CalDAV", Color: "#2856b8", Username: "alice", Password: newPass, SyncEnabled: true, RefreshMinutes: 30})
	if err != nil || updated.Name != "Renamed CalDAV" || updated.RefreshMinutes != 30 || updated.BookID != acc.BookID {
		t.Fatalf("update = %+v err=%v", updated, err)
	}
	if got, _ := sec.Get(calendarPasswordSecret(acc.ID)); got != newPass {
		t.Fatalf("password secret not rotated: %q", got)
	}

	// Delete connection + local book removes events and password secret.
	if err := svc.DeleteCalendarAccount(acc.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.getBook(acc.BookID); err == nil {
		t.Fatal("deleted account book still exists")
	}
	if got, _ := sec.Get(calendarPasswordSecret(acc.ID)); got != "" {
		t.Fatal("password secret still exists after delete")
	}
}
