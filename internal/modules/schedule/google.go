package schedule

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	secretGoogleClientID     = "calendar_google_client_id"
	secretGoogleClientSecret = "calendar_google_client_secret"
	secretGoogleOAuth        = "calendar_google_oauth"

	googleScope = "openid email https://www.googleapis.com/auth/calendar"
)

// These endpoints are variables so tests can point them at httptest servers.
var (
	googleAuthEndpoint     = "https://accounts.google.com/o/oauth2/v2/auth"
	googleTokenEndpoint    = "https://oauth2.googleapis.com/token"
	googleRevokeEndpoint   = "https://oauth2.googleapis.com/revoke"
	googleUserInfoEndpoint = "https://openidconnect.googleapis.com/v1/userinfo"
	googleCalendarAPIBase  = "https://www.googleapis.com/calendar/v3"
	googleOAuthRedirectURI = "http://127.0.0.1:53682/oauth/google/callback"
)

type googleToken struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope"`
	ExpiresAt    int64  `json:"expires_at"`
	Email        string `json:"email"`
}

func (t googleToken) connected() bool {
	return strings.TrimSpace(t.AccessToken) != "" || strings.TrimSpace(t.RefreshToken) != ""
}

func (s *Service) googleAuthConfig() (string, string, error) {
	sec := s.secretStore()
	if sec == nil {
		return "", "", errors.New("secure storage is not available")
	}
	id, err := sec.Get(secretGoogleClientID)
	if err != nil {
		id = ""
	}
	secret, err := sec.Get(secretGoogleClientSecret)
	if err != nil {
		secret = ""
	}
	id = strings.TrimSpace(id)
	secret = strings.TrimSpace(secret)
	if id == "" || secret == "" {
		return id, "", errors.New("add your Google OAuth client ID and client secret first")
	}
	return id, secret, nil
}

// SaveGoogleOAuthClient stores the user's Google OAuth desktop client in the
// OS keychain / secure storage. Changing the client clears an old token.
func (s *Service) SaveGoogleOAuthClient(clientID, clientSecret string) error {
	clientID = strings.TrimSpace(clientID)
	clientSecret = strings.TrimSpace(clientSecret)
	if clientID == "" {
		return errors.New("Google OAuth client ID is required")
	}
	if len(clientID) > 300 {
		return errors.New("Google OAuth client ID is too long")
	}
	if len(clientSecret) > 500 {
		return errors.New("Google OAuth client secret is too long")
	}
	sec := s.secretStore()
	if sec == nil {
		return errors.New("secure storage is not available")
	}
	oldID, _ := sec.Get(secretGoogleClientID)
	if clientSecret == "" {
		clientSecret, _ = sec.Get(secretGoogleClientSecret)
		if strings.TrimSpace(clientSecret) == "" {
			return errors.New("Google OAuth client secret is required")
		}
	}
	if err := sec.Set(secretGoogleClientID, clientID); err != nil {
		return errors.New("could not store the Google client ID securely")
	}
	if err := sec.Set(secretGoogleClientSecret, clientSecret); err != nil {
		return errors.New("could not store the Google client secret securely")
	}
	if oldID != "" && oldID != clientID {
		_ = sec.Delete(secretGoogleOAuth)
	}
	return nil
}

// ClearGoogleOAuthClient disconnects Google and removes the saved client ID,
// client secret and tokens from secure storage.
func (s *Service) ClearGoogleOAuthClient() error {
	s.CancelGoogleOAuth()
	sec := s.secretStore()
	if sec != nil {
		_ = sec.Delete(secretGoogleOAuth)
		_ = sec.Delete(secretGoogleClientID)
		_ = sec.Delete(secretGoogleClientSecret)
	}
	_, _ = s.db.DB().Exec(
		`UPDATE calendar_accounts SET last_error = ?, updated_at = ? WHERE provider = ? AND last_error = ''`,
		"Google Calendar was disconnected. Reconnect to resume sync.", nowRFC(), providerGoogle,
	)
	return nil
}

// DisconnectGoogle revokes the Google token (best effort) and removes the
// stored tokens. Saved client credentials and local emails/events stay.
func (s *Service) DisconnectGoogle() error {
	s.CancelGoogleOAuth()
	sec := s.secretStore()
	if sec == nil {
		return errors.New("secure storage is not available")
	}
	tok, _ := s.getGoogleToken(false)
	if tok.RefreshToken != "" || tok.AccessToken != "" {
		token := tok.RefreshToken
		if token == "" {
			token = tok.AccessToken
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		form := url.Values{"token": {token}}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, googleRevokeEndpoint, strings.NewReader(form.Encode()))
		if err == nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req); err == nil {
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
				_ = resp.Body.Close()
			}
		}
		cancel()
	}
	if err := sec.Delete(secretGoogleOAuth); err != nil {
		return errors.New("could not remove the Google token from secure storage")
	}
	_, _ = s.db.DB().Exec(
		`UPDATE calendar_accounts SET last_error = ?, updated_at = ? WHERE provider = ? AND last_error = ''`,
		"Google Calendar is disconnected. Reconnect and sync to resume.", nowRFC(), providerGoogle,
	)
	return nil
}

func (s *Service) getGoogleToken(require bool) (googleToken, error) {
	sec := s.secretStore()
	var tok googleToken
	if sec == nil {
		if require {
			return tok, errors.New("secure storage is not available")
		}
		return tok, nil
	}
	raw, err := sec.Get(secretGoogleOAuth)
	if err != nil || strings.TrimSpace(raw) == "" {
		if require {
			return tok, errors.New("Google Calendar is not connected")
		}
		return tok, nil
	}
	if err := json.Unmarshal([]byte(raw), &tok); err != nil {
		tok = googleToken{}
	}
	if require && !tok.connected() {
		return tok, errors.New("Google Calendar is not connected")
	}
	return tok, nil
}

func (s *Service) saveGoogleToken(tok googleToken) error {
	sec := s.secretStore()
	if sec == nil {
		return errors.New("secure storage is not available")
	}
	raw, err := json.Marshal(tok)
	if err != nil {
		return err
	}
	if err := sec.Set(secretGoogleOAuth, string(raw)); err != nil {
		return errors.New("could not store the Google token securely")
	}
	return nil
}

// GoogleOAuthStatus reports connection and OAuth flow status without exposing
// tokens or the client secret.
func (s *Service) GoogleOAuthStatus() GoogleOAuthStatus {
	id, secret, _ := s.googleAuthConfig()
	tok, _ := s.getGoogleToken(false)
	s.oauthMu.Lock()
	pending := s.oauthPending
	flowErr := s.oauthError
	s.oauthMu.Unlock()
	st := GoogleOAuthStatus{
		ClientConfigured: id != "" && secret != "",
		ClientID:         id,
		Connected:        tok.connected(),
		Authorized:       tok.connected(),
		Email:            tok.Email,
		Pending:          pending,
		Error:            flowErr,
		RedirectURI:      googleOAuthRedirectURI,
	}
	if tok.AccessToken != "" && tok.RefreshToken == "" && tok.ExpiresAt > 0 && time.Now().Unix() >= tok.ExpiresAt {
		st.Authorized = false
	}
	return st
}

// CancelGoogleOAuth stops a pending OAuth loopback listener.
func (s *Service) CancelGoogleOAuth() {
	s.oauthMu.Lock()
	srv := s.oauthServer
	s.oauthServer = nil
	s.oauthPending = false
	s.oauthMu.Unlock()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
	}
}

// BeginGoogleOAuth starts a temporary loopback callback listener and returns
// the Google authorization URL. The UI opens the URL in the system browser.
func (s *Service) BeginGoogleOAuth() (GoogleOAuthStart, error) {
	clientID, _, err := s.googleAuthConfig()
	if err != nil {
		return GoogleOAuthStart{}, err
	}
	redirectURI := googleOAuthRedirectURI
	u, err := url.Parse(redirectURI)
	if err != nil || u.Host == "" {
		return GoogleOAuthStart{}, errors.New("OAuth redirect URI is invalid")
	}
	s.CancelGoogleOAuth()
	stateBytes := make([]byte, 24)
	if _, err := rand.Read(stateBytes); err != nil {
		return GoogleOAuthStart{}, errors.New("could not create OAuth state")
	}
	verifierBytes := make([]byte, 32)
	if _, err := rand.Read(verifierBytes); err != nil {
		return GoogleOAuthStart{}, errors.New("could not create PKCE verifier")
	}
	state := hex.EncodeToString(stateBytes)
	verifier := base64.RawURLEncoding.EncodeToString(verifierBytes)
	challengeSum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(challengeSum[:])

	ln, err := net.Listen("tcp", u.Host)
	if err != nil {
		return GoogleOAuthStart{}, fmt.Errorf("Google OAuth callback port is not available (%s): %v", u.Host, err)
	}
	expires := time.Now().Add(10 * time.Minute)
	mux := http.NewServeMux()
	var srv *http.Server
	mux.HandleFunc("/oauth/google/callback", func(w http.ResponseWriter, r *http.Request) {
		if time.Now().After(expires) {
			s.failGoogleFlow(w, "The Google sign-in request expired. Start again from Persona.")
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		q := r.URL.Query()
		if got := q.Get("state"); len(got) != len(state) || subtle.ConstantTimeCompare([]byte(got), []byte(state)) != 1 {
			s.failGoogleFlow(w, "The Google sign-in response did not match this request.")
			return
		}
		if e := strings.TrimSpace(q.Get("error")); e != "" {
			if e == "access_denied" {
				e = "access was denied"
			}
			s.failGoogleFlow(w, "Google sign-in failed: "+e)
			return
		}
		code := strings.TrimSpace(q.Get("code"))
		if code == "" {
			s.failGoogleFlow(w, "Google did not return an authorization code.")
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		tok, err := s.exchangeGoogleCode(ctx, clientID, code, verifier, redirectURI)
		if err != nil {
			s.failGoogleFlow(w, err.Error())
			return
		}
		if tok.Email == "" {
			if email, err := s.fetchGoogleEmail(ctx, tok.AccessToken); err == nil {
				tok.Email = email
			}
		}
		if err := s.saveGoogleToken(tok); err != nil {
			s.failGoogleFlow(w, err.Error())
			return
		}
		s.oauthMu.Lock()
		s.oauthPending = false
		s.oauthError = ""
		s.oauthMu.Unlock()
		writeOAuthPage(w, http.StatusOK, "Google Calendar connected", "You can close this tab and return to Persona.")
		go func() {
			time.Sleep(300 * time.Millisecond)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = srv.Shutdown(ctx)
			cancel()
		}()
	})
	srv = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	s.oauthMu.Lock()
	s.oauthServer = srv
	s.oauthPending = true
	s.oauthError = ""
	s.oauthMu.Unlock()
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.oauthMu.Lock()
			if s.oauthServer == srv {
				s.oauthPending = false
				s.oauthError = "Google OAuth callback listener stopped unexpectedly"
				s.oauthServer = nil
			}
			s.oauthMu.Unlock()
		}
	}()

	params := url.Values{
		"client_id":              {clientID},
		"redirect_uri":           {redirectURI},
		"response_type":          {"code"},
		"scope":                  {googleScope},
		"access_type":            {"offline"},
		"prompt":                 {"consent"},
		"include_granted_scopes": {"true"},
		"state":                  {state},
		"code_challenge":         {challenge},
		"code_challenge_method":  {"S256"},
	}
	authURL := googleAuthEndpoint + "?" + params.Encode()
	return GoogleOAuthStart{AuthURL: authURL, RedirectURI: redirectURI, ExpiresIn: 600}, nil
}

func (s *Service) failGoogleFlow(w http.ResponseWriter, msg string) {
	s.oauthMu.Lock()
	s.oauthPending = false
	s.oauthError = msg
	if srv := s.oauthServer; srv != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = srv.Shutdown(ctx)
			cancel()
		}()
		s.oauthServer = nil
	}
	s.oauthMu.Unlock()
	writeOAuthPage(w, http.StatusBadRequest, "Google Calendar connection failed", msg)
}

func writeOAuthPage(w http.ResponseWriter, status int, title, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><title>%s</title></head>`+
		`<body style="margin:0;font-family:Segoe UI,system-ui,sans-serif;background:#f6f5f1;color:#17181a;display:flex;align-items:center;justify-content:center;min-height:100vh">`+
		`<div style="max-width:460px;margin:24px;padding:28px;background:#fff;border:1px solid #e3dfd6;border-radius:14px;box-shadow:0 12px 30px rgba(23,24,26,.08)">`+
		`<h1 style="margin:0 0 8px;font-size:19px;font-weight:600">%s</h1><p style="margin:0;line-height:1.55;font-size:14px;color:#3b3e44">%s</p></div></body></html>`,
		html.EscapeString(title), html.EscapeString(title), html.EscapeString(message))
}

type googleTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope"`
	ExpiresIn    int64  `json:"expires_in"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

func googleOAuthError(resp googleTokenResponse, fallback string) string {
	if resp.Error != "" {
		msg := resp.Error
		if resp.ErrorDesc != "" {
			msg += ": " + resp.ErrorDesc
		}
		return msg
	}
	return fallback
}

func (s *Service) exchangeGoogleCode(ctx context.Context, clientID, code, verifier, redirectURI string) (googleToken, error) {
	sec := s.secretStore()
	if sec == nil {
		return googleToken{}, errors.New("secure storage is not available")
	}
	clientSecret, _ := sec.Get(secretGoogleClientSecret)
	form := url.Values{
		"client_id":     {clientID},
		"client_secret": {strings.TrimSpace(clientSecret)},
		"code":          {code},
		"code_verifier": {verifier},
		"grant_type":    {"authorization_code"},
		"redirect_uri":  {redirectURI},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, googleTokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return googleToken{}, errors.New("could not build the Google token request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return googleToken{}, errors.New("could not reach Google to exchange the sign-in code")
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return googleToken{}, errors.New("could not read the Google token response")
	}
	var tr googleTokenResponse
	_ = json.Unmarshal(data, &tr)
	if resp.StatusCode != http.StatusOK || tr.AccessToken == "" {
		return googleToken{}, errors.New("Google token exchange failed: " + googleOAuthError(tr, resp.Status))
	}
	tok := googleToken{
		AccessToken:  tr.AccessToken,
		RefreshToken: tr.RefreshToken,
		TokenType:    tr.TokenType,
		Scope:        tr.Scope,
		ExpiresAt:    time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second).Unix(),
	}
	if tok.ExpiresAt <= time.Now().Unix() {
		tok.ExpiresAt = time.Now().Add(time.Hour).Unix()
	}
	return tok, nil
}

func (s *Service) fetchGoogleEmail(ctx context.Context, accessToken string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, googleUserInfoEndpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", errors.New("userinfo failed")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return "", err
	}
	var out struct {
		Email string `json:"email"`
	}
	_ = json.Unmarshal(data, &out)
	return strings.TrimSpace(out.Email), nil
}

// googleAccessToken returns a valid access token, refreshing it when needed.
func (s *Service) googleAccessToken(ctx context.Context) (string, error) {
	clientID, clientSecret, err := s.googleAuthConfig()
	if err != nil {
		return "", err
	}
	tok, err := s.getGoogleToken(true)
	if err != nil {
		return "", err
	}
	if tok.AccessToken != "" && (tok.ExpiresAt == 0 || time.Now().Unix() < tok.ExpiresAt-60) {
		return tok.AccessToken, nil
	}
	if tok.RefreshToken == "" {
		return "", errors.New("Google Calendar authorization expired. Reconnect Google in Calendars.")
	}
	form := url.Values{
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"refresh_token": {tok.RefreshToken},
		"grant_type":    {"refresh_token"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, googleTokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", errors.New("could not build the Google token refresh request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return "", errors.New("could not reach Google to refresh the calendar token")
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", errors.New("could not read the Google token refresh response")
	}
	var tr googleTokenResponse
	_ = json.Unmarshal(data, &tr)
	if resp.StatusCode != http.StatusOK || tr.AccessToken == "" {
		msg := googleOAuthError(tr, resp.Status)
		if strings.Contains(msg, "invalid_grant") {
			return "", errors.New("Google Calendar authorization was revoked or expired. Reconnect Google in Calendars.")
		}
		return "", errors.New("Google token refresh failed: " + msg)
	}
	tok.AccessToken = tr.AccessToken
	if tr.RefreshToken != "" {
		tok.RefreshToken = tr.RefreshToken
	}
	if tr.Scope != "" {
		tok.Scope = tr.Scope
	}
	tok.ExpiresAt = time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second).Unix()
	if tok.ExpiresAt <= time.Now().Unix() {
		tok.ExpiresAt = time.Now().Add(time.Hour).Unix()
	}
	if err := s.saveGoogleToken(tok); err != nil {
		return "", err
	}
	return tok.AccessToken, nil
}

func googleCalendarBase() string {
	return strings.TrimRight(googleCalendarAPIBase, "/")
}

func googleAPIError(status int, data []byte) error {
	var envelope struct {
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Status  string `json:"status"`
		} `json:"error"`
	}
	_ = json.Unmarshal(data, &envelope)
	msg := strings.TrimSpace(envelope.Error.Message)
	if msg == "" {
		msg = http.StatusText(status)
	}
	if len(msg) > 200 {
		msg = msg[:200]
	}
	switch status {
	case http.StatusUnauthorized:
		return errors.New("Google Calendar authorization failed. Reconnect Google in Calendars.")
	case http.StatusForbidden:
		return errors.New("Google Calendar permission denied. Reconnect Google and allow calendar access.")
	case http.StatusNotFound:
		return errors.New("Google calendar was not found or is no longer shared: " + msg)
	default:
		return fmt.Errorf("Google Calendar returned %d: %s", status, msg)
	}
}

func (s *Service) googleJSON(ctx context.Context, method, apiURL string, body any, headers map[string]string) (int, []byte, http.Header, error) {
	token, err := s.googleAccessToken(ctx)
	if err != nil {
		return 0, nil, nil, err
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, nil, err
		}
		reader = strings.NewReader(string(raw))
	}
	req, err := http.NewRequestWithContext(ctx, method, apiURL, reader)
	if err != nil {
		return 0, nil, nil, errors.New("could not build the Google Calendar request")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Persona/0.1.0")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return 0, nil, nil, errors.New("could not reach Google Calendar")
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
	if err != nil {
		return resp.StatusCode, nil, resp.Header, errors.New("could not read the Google Calendar response")
	}
	return resp.StatusCode, data, resp.Header, nil
}

// GoogleCalendarList lists calendars available to the connected account.
func (s *Service) GoogleCalendarList() ([]GoogleCalendarChoice, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out := []GoogleCalendarChoice{}
	pageToken := ""
	for pages := 0; pages < 10; pages++ {
		params := url.Values{"minAccessRole": {"reader"}, "maxResults": {"250"}}
		if pageToken != "" {
			params.Set("pageToken", pageToken)
		}
		apiURL := googleCalendarBase() + "/users/me/calendarList?" + params.Encode()
		status, data, _, err := s.googleJSON(ctx, http.MethodGet, apiURL, nil, nil)
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, googleAPIError(status, data)
		}
		var resp struct {
			Items []struct {
				ID              string `json:"id"`
				Summary         string `json:"summary"`
				SummaryOverride string `json:"summaryOverride"`
				BackgroundColor string `json:"backgroundColor"`
				Primary         bool   `json:"primary"`
			} `json:"items"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			return nil, errors.New("could not read the Google calendar list")
		}
		for _, it := range resp.Items {
			id := strings.TrimSpace(it.ID)
			if id == "" {
				continue
			}
			name := strings.TrimSpace(it.SummaryOverride)
			if name == "" {
				name = strings.TrimSpace(it.Summary)
			}
			if name == "" {
				name = id
			}
			color := strings.TrimSpace(it.BackgroundColor)
			if !validHexColor(color) {
				color = "#2856b8"
			}
			out = append(out, GoogleCalendarChoice{ID: id, Summary: name, Primary: it.Primary, Color: color})
			if len(out) >= 250 {
				break
			}
		}
		pageToken = resp.NextPageToken
		if pageToken == "" {
			break
		}
	}
	return out, nil
}

// --- Google provider ---

type googleProvider struct {
	svc *Service
}

type googleEvent struct {
	Kind        string `json:"kind"`
	ETag        string `json:"etag"`
	ID          string `json:"id"`
	ICalUID     string `json:"iCalUID"`
	Status      string `json:"status"`
	Summary     string `json:"summary"`
	Description string `json:"description"`
	Location    string `json:"location"`
	Updated     string `json:"updated"`
	Start       struct {
		Date     string `json:"date"`
		DateTime string `json:"dateTime"`
		TimeZone string `json:"timeZone"`
	} `json:"start"`
	End struct {
		Date     string `json:"date"`
		DateTime string `json:"dateTime"`
		TimeZone string `json:"timeZone"`
	} `json:"end"`
	Recurrence []string `json:"recurrence"`
	Reminders  struct {
		UseDefault bool `json:"useDefault"`
		Overrides  []struct {
			Method  string `json:"method"`
			Minutes int    `json:"minutes"`
		} `json:"overrides"`
	} `json:"reminders"`
}

func googleItemToRemote(ev googleEvent) (remoteItem, bool) {
	id := strings.TrimSpace(ev.ID)
	if id == "" {
		return remoteItem{}, false
	}
	allDay := strings.TrimSpace(ev.Start.Date) != ""
	var start, end time.Time
	var err error
	if allDay {
		start, err = time.ParseInLocation(dateLayout, strings.TrimSpace(ev.Start.Date), time.Local)
		if err != nil {
			return remoteItem{}, false
		}
		endDate := strings.TrimSpace(ev.End.Date)
		if endDate == "" {
			end = start.AddDate(0, 0, 1)
		} else if end, err = time.ParseInLocation(dateLayout, endDate, time.Local); err != nil {
			end = start.AddDate(0, 0, 1)
		}
		if !end.After(start) {
			end = start.AddDate(0, 0, 1)
		}
		start = start.UTC()
		end = end.UTC()
	} else {
		start, err = time.Parse(time.RFC3339, strings.TrimSpace(ev.Start.DateTime))
		if err != nil {
			return remoteItem{}, false
		}
		endRaw := strings.TrimSpace(ev.End.DateTime)
		if endRaw == "" {
			end = start.Add(time.Hour)
		} else if end, err = time.Parse(time.RFC3339, endRaw); err != nil {
			end = start.Add(time.Hour)
		}
		if !end.After(start) {
			end = start.Add(time.Hour)
		}
	}
	title := strings.TrimSpace(ev.Summary)
	if title == "" {
		title = "Untitled event"
	}
	rrule := ""
	for _, line := range ev.Recurrence {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToUpper(line), "RRULE:") {
			rrule = strings.TrimSpace(line[len("RRULE:"):])
			break
		}
	}
	reminders := []int{}
	for _, ov := range ev.Reminders.Overrides {
		if ov.Minutes >= 0 && ov.Minutes <= maxReminderMin {
			reminders = append(reminders, ov.Minutes)
		}
	}
	reminders, _ = normalizeReminderMinutes(reminders)
	return remoteItem{
		RemoteID:        id,
		UID:             strings.TrimSpace(ev.ICalUID),
		ETag:            strings.TrimSpace(ev.ETag),
		UpdatedAt:       strings.TrimSpace(ev.Updated),
		Title:           title,
		Description:     strings.TrimSpace(ev.Description),
		Location:        strings.TrimSpace(ev.Location),
		StartAt:         start.UTC().Format(time.RFC3339),
		EndAt:           end.UTC().Format(time.RFC3339),
		AllDay:          allDay,
		RRule:           rrule,
		ReminderMinutes: reminders,
	}, true
}

func (p *googleProvider) fetch(ctx context.Context, acc CalendarAccount, mappings map[string]eventMapping) (remoteFetch, error) {
	base := googleCalendarBase() + "/calendars/" + url.PathEscape(strings.TrimSpace(acc.CalendarID)) + "/events"
	out := remoteFetch{Items: []remoteItem{}}
	incremental := strings.TrimSpace(acc.SyncToken) != ""
	pageToken := ""
	seenIDs := map[string]bool{}
	for pages := 0; pages < 20; pages++ {
		params := url.Values{"maxResults": {"2500"}, "singleEvents": {"false"}}
		if incremental {
			params.Set("syncToken", acc.SyncToken)
			params.Set("showDeleted", "true")
		} else {
			params.Set("showDeleted", "false")
			params.Set("timeMin", time.Now().AddDate(-2, 0, 0).UTC().Format(time.RFC3339))
		}
		if pageToken != "" {
			params.Set("pageToken", pageToken)
		}
		status, data, _, err := p.svc.googleJSON(ctx, http.MethodGet, base+"?"+params.Encode(), nil, nil)
		if err != nil {
			return remoteFetch{}, err
		}
		if status == http.StatusGone {
			return remoteFetch{}, errGoogleGone
		}
		if status != http.StatusOK {
			return remoteFetch{}, googleAPIError(status, data)
		}
		var resp struct {
			Items         []googleEvent `json:"items"`
			NextPageToken string        `json:"nextPageToken"`
			NextSyncToken string        `json:"nextSyncToken"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			return remoteFetch{}, errors.New("could not read the Google Calendar events")
		}
		for _, ev := range resp.Items {
			if strings.EqualFold(strings.TrimSpace(ev.Status), "cancelled") {
				id := strings.TrimSpace(ev.ID)
				if id != "" {
					out.Items = append(out.Items, remoteItem{RemoteID: id, Deleted: true})
				}
				continue
			}
			item, ok := googleItemToRemote(ev)
			if !ok {
				continue
			}
			if seenIDs[item.RemoteID] {
				continue
			}
			seenIDs[item.RemoteID] = true
			out.Items = append(out.Items, item)
			if !incremental {
				out.ActiveIDs = append(out.ActiveIDs, item.RemoteID)
			}
		}
		pageToken = resp.NextPageToken
		if resp.NextSyncToken != "" {
			out.NextToken = resp.NextSyncToken
		}
		if pageToken == "" {
			break
		}
	}
	out.Snapshot = !incremental
	if out.NextToken == "" {
		return remoteFetch{}, errors.New("Google Calendar did not return a sync token")
	}
	return out, nil
}

func googleEventPayload(row eventRow) map[string]any {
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
	payload := map[string]any{
		"summary":     row.Title,
		"description": row.Description,
		"location":    row.Location,
	}
	if row.AllDay {
		s := start.In(time.Local)
		e := end.In(time.Local)
		startDay := time.Date(s.Year(), s.Month(), s.Day(), 0, 0, 0, 0, time.Local)
		endDay := time.Date(e.Year(), e.Month(), e.Day(), 0, 0, 0, 0, time.Local)
		if !endDay.After(startDay) {
			endDay = startDay.AddDate(0, 0, 1)
		}
		payload["start"] = map[string]any{"date": startDay.Format(dateLayout)}
		payload["end"] = map[string]any{"date": endDay.Format(dateLayout)}
	} else {
		payload["start"] = map[string]any{"dateTime": start.UTC().Format(time.RFC3339)}
		payload["end"] = map[string]any{"dateTime": end.UTC().Format(time.RFC3339)}
	}
	if strings.TrimSpace(row.RRule) != "" {
		payload["recurrence"] = []string{"RRULE:" + strings.TrimSpace(row.RRule)}
	} else {
		payload["recurrence"] = []string{}
	}
	overrides := []map[string]any{}
	for _, m := range decodeReminders(row.ReminderJSON) {
		overrides = append(overrides, map[string]any{"method": "popup", "minutes": m})
	}
	payload["reminders"] = map[string]any{"useDefault": false, "overrides": overrides}
	return payload
}

func (p *googleProvider) create(ctx context.Context, acc CalendarAccount, row eventRow) (remoteItem, error) {
	apiURL := googleCalendarBase() + "/calendars/" + url.PathEscape(strings.TrimSpace(acc.CalendarID)) + "/events"
	status, data, _, err := p.svc.googleJSON(ctx, http.MethodPost, apiURL, googleEventPayload(row), nil)
	if err != nil {
		return remoteItem{}, err
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return remoteItem{}, googleAPIError(status, data)
	}
	var ev googleEvent
	if err := json.Unmarshal(data, &ev); err != nil {
		return remoteItem{}, errors.New("could not read the created Google event")
	}
	item, ok := googleItemToRemote(ev)
	if !ok {
		return remoteItem{}, errors.New("Google returned an unreadable event")
	}
	return item, nil
}

func (p *googleProvider) update(ctx context.Context, acc CalendarAccount, m eventMapping, row eventRow) (remoteItem, error) {
	apiURL := googleCalendarBase() + "/calendars/" + url.PathEscape(strings.TrimSpace(acc.CalendarID)) + "/events/" + url.PathEscape(m.RemoteID)
	headers := map[string]string{}
	if strings.TrimSpace(m.RemoteETag) != "" {
		headers["If-Match"] = m.RemoteETag
	}
	status, data, _, err := p.svc.googleJSON(ctx, http.MethodPut, apiURL, googleEventPayload(row), headers)
	if err != nil {
		return remoteItem{}, err
	}
	if status == http.StatusPreconditionFailed || status == http.StatusConflict {
		return remoteItem{}, errRemoteConflict
	}
	if status == http.StatusNotFound {
		return remoteItem{}, errRemoteNotFound
	}
	if status != http.StatusOK {
		return remoteItem{}, googleAPIError(status, data)
	}
	var ev googleEvent
	if err := json.Unmarshal(data, &ev); err != nil {
		return remoteItem{}, errors.New("could not read the updated Google event")
	}
	item, ok := googleItemToRemote(ev)
	if !ok {
		return remoteItem{}, errors.New("Google returned an unreadable event")
	}
	return item, nil
}

func (p *googleProvider) remove(ctx context.Context, acc CalendarAccount, remoteID, etag string) error {
	apiURL := googleCalendarBase() + "/calendars/" + url.PathEscape(strings.TrimSpace(acc.CalendarID)) + "/events/" + url.PathEscape(remoteID)
	headers := map[string]string{}
	if strings.TrimSpace(etag) != "" {
		headers["If-Match"] = etag
	}
	status, data, _, err := p.svc.googleJSON(ctx, http.MethodDelete, apiURL, nil, headers)
	if err != nil {
		return err
	}
	if status == http.StatusNoContent || status == http.StatusOK {
		return nil
	}
	if status == http.StatusNotFound || status == http.StatusGone {
		return errRemoteNotFound
	}
	if status == http.StatusPreconditionFailed || status == http.StatusConflict {
		return errRemoteConflict
	}
	return googleAPIError(status, data)
}

func (p *googleProvider) get(ctx context.Context, acc CalendarAccount, remoteID string) (remoteItem, error) {
	apiURL := googleCalendarBase() + "/calendars/" + url.PathEscape(strings.TrimSpace(acc.CalendarID)) + "/events/" + url.PathEscape(remoteID)
	status, data, _, err := p.svc.googleJSON(ctx, http.MethodGet, apiURL, nil, nil)
	if err != nil {
		return remoteItem{}, err
	}
	if status == http.StatusNotFound || status == http.StatusGone {
		return remoteItem{}, errRemoteNotFound
	}
	if status != http.StatusOK {
		return remoteItem{}, googleAPIError(status, data)
	}
	var ev googleEvent
	if err := json.Unmarshal(data, &ev); err != nil {
		return remoteItem{}, errors.New("could not read the Google event")
	}
	item, ok := googleItemToRemote(ev)
	if !ok {
		return remoteItem{}, errors.New("Google returned an unreadable event")
	}
	return item, nil
}
