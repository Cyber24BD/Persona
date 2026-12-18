package backupsync

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// buildRemoteFromConfig validates cfg and constructs the provider adapter.
func buildRemoteFromConfig(cfg RemoteConfig, client *http.Client) (Remote, error) {
	cfg, err := ValidateRemoteConfig(cfg)
	if err != nil {
		return nil, err
	}
	if client == nil {
		client = newHTTPClient()
	}
	switch cfg.Provider {
	case ProviderSupabase:
		r, err := newSupabaseRemote(cfg, client)
		if err != nil {
			return nil, err
		}
		return r, nil
	case ProviderFirebase:
		r, err := newFirebaseRemote(cfg, client, defaultFirebaseEndpoints(cfg.FirebaseProjectID, cfg.FirebaseBucket))
		if err != nil {
			return nil, err
		}
		return r, nil
	}
	return nil, errors.New("unsupported sync provider")
}

// --- Supabase ---

type supabaseRemote struct {
	baseURL    string
	anonKey    string
	objectsURL string
	blobsURL   string
	client     *http.Client
}

type supabaseObject struct {
	Key     string          `json:"key"`
	Payload string          `json:"payload"`
	Version json.RawMessage `json:"version"`
}

func newSupabaseRemote(cfg RemoteConfig, client *http.Client) (*supabaseRemote, error) {
	base := strings.TrimRight(cfg.SupabaseURL, "/")
	return &supabaseRemote{
		baseURL:    base,
		anonKey:    cfg.SupabaseAnonKey,
		objectsURL: base + "/rest/v1/persona_sync_objects",
		blobsURL:   base + "/rest/v1/persona_sync_blobs",
		client:     client,
	}, nil
}

func (s *supabaseRemote) Provider() string { return ProviderSupabase }

func (s *supabaseRemote) headers() map[string]string {
	return map[string]string{
		"apikey":        s.anonKey,
		"Authorization": "Bearer " + s.anonKey,
		"Accept":        "application/json",
	}
}

func parseVersionRaw(raw json.RawMessage) string {
	v := strings.TrimSpace(string(raw))
	v = strings.Trim(v, `"`)
	if v == "" || v == "null" {
		return "1"
	}
	return v
}

func (s *supabaseRemote) ListObjects(ctx context.Context) ([]RemoteObject, error) {
	out := []RemoteObject{}
	const pageSize = 500
	for page := 0; page < 1000; page++ {
		endpoint := fmt.Sprintf("%s?select=key,payload,version&order=key.asc&limit=%d&offset=%d", s.objectsURL, pageSize, page*pageSize)
		data, status, err := doJSONRequest(ctx, s.client, "Supabase", "list objects", http.MethodGet, endpoint, s.headers(), nil, maxListResponseBytes)
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, &httpStatusError{Provider: "Supabase", Op: "list objects", Status: status, Detail: friendlyHTTPMessage(status, sanitizeBody(data))}
		}
		var rows []supabaseObject
		if err := json.Unmarshal(data, &rows); err != nil {
			return nil, errors.New("Supabase returned an invalid object list")
		}
		for _, r := range rows {
			if r.Key == "" {
				continue
			}
			payload, err := base64.StdEncoding.DecodeString(r.Payload)
			if err != nil {
				return nil, errors.New("Supabase returned an invalid encrypted object")
			}
			if len(payload) > maxObjectPayloadBytes+1024 {
				return nil, errors.New("Supabase returned an oversized sync object")
			}
			out = append(out, RemoteObject{Key: r.Key, Version: parseVersionRaw(r.Version), Payload: payload})
		}
		if len(rows) < pageSize {
			break
		}
	}
	return out, nil
}

func (s *supabaseRemote) PutObject(ctx context.Context, key string, payload []byte, ifVersion string) (string, error) {
	h := s.headers()
	h["Content-Type"] = "application/json"
	h["Prefer"] = "return=representation"
	b64 := base64.StdEncoding.EncodeToString(payload)
	now := time.Now().UTC().Format(time.RFC3339)
	if ifVersion == "" {
		body := []map[string]any{{
			"key": key, "payload": b64, "version": 1, "updated_at": now,
		}}
		data, status, err := doJSONRequest(ctx, s.client, "Supabase", "upload object", http.MethodPost, s.objectsURL, h, body, maxListResponseBytes)
		if status == http.StatusConflict {
			return "", ErrConflict
		}
		if err != nil {
			return "", err
		}
		if status != http.StatusCreated && status != http.StatusOK {
			return "", &httpStatusError{Provider: "Supabase", Op: "upload object", Status: status, Detail: friendlyHTTPMessage(status, sanitizeBody(data))}
		}
		var rows []supabaseObject
		_ = json.Unmarshal(data, &rows)
		if len(rows) > 0 {
			return parseVersionRaw(rows[0].Version), nil
		}
		return "1", nil
	}
	old, err := strconv.ParseInt(strings.TrimSpace(ifVersion), 10, 64)
	if err != nil || old < 0 {
		return "", errors.New("invalid remote object version")
	}
	next := old + 1
	endpoint := fmt.Sprintf("%s?key=eq.%s&version=eq.%d", s.objectsURL, url.QueryEscape(key), old)
	body := map[string]any{"payload": b64, "version": next, "updated_at": now}
	data, status, err := doJSONRequest(ctx, s.client, "Supabase", "update object", http.MethodPatch, endpoint, h, body, maxListResponseBytes)
	if status == http.StatusConflict {
		return "", ErrConflict
	}
	if err != nil {
		return "", err
	}
	var rows []supabaseObject
	_ = json.Unmarshal(data, &rows)
	if len(rows) == 0 {
		return "", ErrConflict
	}
	return parseVersionRaw(rows[0].Version), nil
}

// validSHA validates a plaintext attachment SHA-256 checksum.
func validSHA(sha string) bool { return shaRe.MatchString(sha) }

// validBlobID validates a space-scoped attachment blob identifier.
func validBlobID(id string) bool { return blobIDRe.MatchString(id) }

func (s *supabaseRemote) HasBlob(ctx context.Context, sha string) (bool, error) {
	if !validBlobID(sha) {
		return false, errors.New("invalid attachment checksum")
	}
	endpoint := s.blobsURL + "?blob_id=eq." + url.QueryEscape(sha) + "&select=blob_id&limit=1"
	data, _, err := doJSONRequest(ctx, s.client, "Supabase", "check attachment", http.MethodGet, endpoint, s.headers(), nil, 1<<20)
	if err != nil {
		return false, err
	}
	var rows []map[string]any
	if err := json.Unmarshal(data, &rows); err != nil {
		return false, errors.New("Supabase returned an invalid attachment response")
	}
	return len(rows) > 0, nil
}

func (s *supabaseRemote) PutBlob(ctx context.Context, sha string, data []byte) error {
	if !validBlobID(sha) {
		return errors.New("invalid attachment checksum")
	}
	if len(data) > maxBlobFetchBytes {
		return errors.New("attachment blob is too large")
	}
	h := s.headers()
	h["Content-Type"] = "application/json"
	h["Prefer"] = "return=minimal"
	body := map[string]any{
		"blob_id": sha, "payload": base64.StdEncoding.EncodeToString(data), "updated_at": time.Now().UTC().Format(time.RFC3339),
	}
	raw, status, err := doJSONRequest(ctx, s.client, "Supabase", "upload attachment", http.MethodPost, s.blobsURL, h, body, 1<<20)
	if status == http.StatusConflict {
		return nil // content-addressed blob already exists
	}
	if err != nil {
		return err
	}
	if status != http.StatusCreated && status != http.StatusOK && status != http.StatusNoContent {
		return &httpStatusError{Provider: "Supabase", Op: "upload attachment", Status: status, Detail: friendlyHTTPMessage(status, sanitizeBody(raw))}
	}
	return nil
}

func (s *supabaseRemote) GetBlob(ctx context.Context, sha string) ([]byte, error) {
	if !validBlobID(sha) {
		return nil, errors.New("invalid attachment checksum")
	}
	endpoint := s.blobsURL + "?blob_id=eq." + url.QueryEscape(sha) + "&select=payload&limit=1"
	data, _, err := doJSONRequest(ctx, s.client, "Supabase", "download attachment", http.MethodGet, endpoint, s.headers(), nil, 64<<20)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Payload string `json:"payload"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, errors.New("Supabase returned an invalid attachment response")
	}
	if len(rows) == 0 {
		return nil, errors.New("attachment is not available on the sync provider")
	}
	raw, err := base64.StdEncoding.DecodeString(rows[0].Payload)
	if err != nil {
		return nil, errors.New("Supabase returned an invalid encrypted attachment")
	}
	if len(raw) > maxBlobFetchBytes+1024 {
		return nil, errors.New("attachment blob is too large")
	}
	return raw, nil
}

// --- Firebase ---

type firebaseRemote struct {
	cfg       RemoteConfig
	endpoints FirebaseEndpoints
	client    *http.Client

	mu        sync.Mutex
	token     string
	tokenExp  time.Time
	refreshed bool
}

func newFirebaseRemote(cfg RemoteConfig, client *http.Client, endpoints FirebaseEndpoints) (*firebaseRemote, error) {
	if endpoints.Identity == "" || endpoints.Firestore == "" || endpoints.Storage == "" {
		return nil, errors.New("Firebase endpoints are not configured")
	}
	return &firebaseRemote{
		cfg:       cfg,
		endpoints: endpoints,
		client:    client,
	}, nil
}

func (f *firebaseRemote) Provider() string { return ProviderFirebase }

func (f *firebaseRemote) authToken(ctx context.Context, force bool) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !force && f.token != "" && time.Now().Before(f.tokenExp.Add(-45*time.Second)) {
		return f.token, nil
	}
	endpoint := f.endpoints.Identity + "/accounts:signUp?key=" + url.QueryEscape(f.cfg.FirebaseAPIKey)
	body := map[string]any{"returnSecureToken": true}
	data, status, err := doJSONRequest(ctx, f.client, "Firebase", "sign in anonymously", http.MethodPost, endpoint, nil, body, 1<<20)
	if err != nil {
		if status == http.StatusBadRequest {
			return "", &httpStatusError{Provider: "Firebase", Op: "sign in anonymously", Status: status, Detail: "anonymous sign-in failed - enable Anonymous authentication in Firebase and check the web API key"}
		}
		return "", err
	}
	var parsed struct {
		IDToken   string `json:"idToken"`
		ExpiresIn string `json:"expiresIn"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil || parsed.IDToken == "" {
		return "", errors.New("Firebase returned an invalid anonymous sign-in response")
	}
	secs := int64(3600)
	if parsed.ExpiresIn != "" {
		if n, convErr := strconv.ParseInt(parsed.ExpiresIn, 10, 64); convErr == nil && n > 0 {
			secs = n
		}
	}
	f.token = parsed.IDToken
	f.tokenExp = time.Now().Add(time.Duration(secs) * time.Second)
	f.refreshed = true
	return f.token, nil
}

func (f *firebaseRemote) invalidateToken() {
	f.mu.Lock()
	f.token = ""
	f.tokenExp = time.Time{}
	f.mu.Unlock()
}

func (f *firebaseRemote) doFirebase(ctx context.Context, op, method, endpoint string, body []byte, contentType string, authed bool, limit int64) ([]byte, int, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		var reader io.Reader
		if body != nil {
			reader = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
		if err != nil {
			return nil, 0, &httpStatusError{Provider: "Firebase", Op: op, Status: 0, Detail: "invalid request"}
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if authed {
			token, aerr := f.authToken(ctx, attempt > 0)
			if aerr != nil {
				return nil, 0, aerr
			}
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := f.client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, 0, ctx.Err()
			}
			return nil, 0, &httpStatusError{Provider: "Firebase", Op: op, Status: 0, Detail: "network request failed"}
		}
		if limit <= 0 || limit > maxListResponseBytes {
			limit = maxListResponseBytes
		}
		data, readErr := readLimitedResponse(resp, limit)
		if readErr != nil {
			return nil, resp.StatusCode, readErr
		}
		if resp.StatusCode == http.StatusUnauthorized && authed && attempt == 0 {
			f.invalidateToken()
			lastErr = &httpStatusError{Provider: "Firebase", Op: op, Status: resp.StatusCode, Detail: "authentication expired"}
			continue
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return data, resp.StatusCode, nil
		}
		detail := friendlyHTTPMessage(resp.StatusCode, sanitizeBody(data))
		return data, resp.StatusCode, &httpStatusError{Provider: "Firebase", Op: op, Status: resp.StatusCode, Detail: detail}
	}
	if lastErr != nil {
		return nil, http.StatusUnauthorized, lastErr
	}
	return nil, 0, errors.New("Firebase request failed")
}

func (f *firebaseRemote) ListObjects(ctx context.Context) ([]RemoteObject, error) {
	out := []RemoteObject{}
	pageToken := ""
	base := f.endpoints.Firestore + "/persona_sync_objects"
	for page := 0; page < 500; page++ {
		endpoint := base + "?pageSize=300"
		if pageToken != "" {
			endpoint += "&pageToken=" + url.QueryEscape(pageToken)
		}
		data, _, err := f.doFirebase(ctx, "list objects", http.MethodGet, endpoint, nil, "", true, maxListResponseBytes)
		if err != nil {
			return nil, err
		}
		var parsed struct {
			Documents []struct {
				Name       string `json:"name"`
				UpdateTime string `json:"updateTime"`
				Fields     map[string]struct {
					StringValue string `json:"stringValue"`
				} `json:"fields"`
			} `json:"documents"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := json.Unmarshal(data, &parsed); err != nil {
			return nil, errors.New("Firebase returned an invalid object list")
		}
		for _, doc := range parsed.Documents {
			idx := strings.LastIndex(doc.Name, "/")
			if idx < 0 || idx == len(doc.Name)-1 {
				continue
			}
			id := doc.Name[idx+1:]
			keyBytes, err := base64.RawURLEncoding.DecodeString(id)
			if err != nil {
				return nil, errors.New("Firebase returned an invalid object id")
			}
			field, ok := doc.Fields["payload"]
			if !ok {
				continue
			}
			payload, err := base64.StdEncoding.DecodeString(field.StringValue)
			if err != nil {
				return nil, errors.New("Firebase returned an invalid encrypted object")
			}
			if len(payload) > maxObjectPayloadBytes+1024 {
				return nil, errors.New("Firebase returned an oversized sync object")
			}
			version := doc.UpdateTime
			if version == "" {
				version = fmt.Sprintf("1")
			}
			out = append(out, RemoteObject{Key: string(keyBytes), Version: version, Payload: payload})
		}
		if parsed.NextPageToken == "" {
			break
		}
		pageToken = parsed.NextPageToken
	}
	return out, nil
}

func (f *firebaseRemote) PutObject(ctx context.Context, key string, payload []byte, ifVersion string) (string, error) {
	docID := base64.RawURLEncoding.EncodeToString([]byte(key))
	endpoint := f.endpoints.Firestore + "/persona_sync_objects/" + docID
	if ifVersion == "" {
		endpoint += "?currentDocument.exists=false"
	} else {
		endpoint += "?currentDocument.updateTime=" + url.QueryEscape(ifVersion)
	}
	body := map[string]any{
		"fields": map[string]any{
			"payload": map[string]any{"stringValue": base64.StdEncoding.EncodeToString(payload)},
		},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	data, status, err := f.doFirebase(ctx, "upload object", http.MethodPatch, endpoint, raw, "application/json", true, 1<<20)
	if status == http.StatusConflict || status == http.StatusPreconditionFailed {
		return "", ErrConflict
	}
	if err != nil {
		if status == http.StatusBadRequest && (strings.Contains(string(data), "FAILED_PRECONDITION") || strings.Contains(string(data), "update_time") || strings.Contains(string(data), "updateTime")) {
			return "", ErrConflict
		}
		return "", err
	}
	var parsed struct {
		UpdateTime string `json:"updateTime"`
	}
	_ = json.Unmarshal(data, &parsed)
	if parsed.UpdateTime == "" {
		return "", ErrConflict
	}
	return parsed.UpdateTime, nil
}

func (f *firebaseRemote) blobURL(sha string, media bool) string {
	name := "persona_sync/blobs/" + sha
	u := f.endpoints.Storage + "?name=" + url.QueryEscape(name)
	if media {
		u += "&alt=media"
	}
	return u
}

func (f *firebaseRemote) HasBlob(ctx context.Context, sha string) (bool, error) {
	if !validBlobID(sha) {
		return false, errors.New("invalid attachment checksum")
	}
	_, status, err := f.doFirebase(ctx, "check attachment", http.MethodGet, f.blobURL(sha, false), nil, "", true, 1<<20)
	if status == http.StatusNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (f *firebaseRemote) PutBlob(ctx context.Context, sha string, data []byte) error {
	if !validBlobID(sha) {
		return errors.New("invalid attachment checksum")
	}
	if len(data) > maxBlobFetchBytes {
		return errors.New("attachment blob is too large")
	}
	name := "persona_sync/blobs/" + sha
	endpoint := f.endpoints.Storage + "?uploadType=media&name=" + url.QueryEscape(name)
	_, _, err := f.doFirebase(ctx, "upload attachment", http.MethodPost, endpoint, data, "application/octet-stream", true, 1<<20)
	return err
}

func (f *firebaseRemote) GetBlob(ctx context.Context, sha string) ([]byte, error) {
	if !validBlobID(sha) {
		return nil, errors.New("invalid attachment checksum")
	}
	data, status, err := f.doFirebase(ctx, "download attachment", http.MethodGet, f.blobURL(sha, true), nil, "", true, maxBlobFetchBytes+1024)
	if status == http.StatusNotFound {
		return nil, errors.New("attachment is not available on the sync provider")
	}
	if err != nil {
		return nil, err
	}
	if len(data) > maxBlobFetchBytes {
		return nil, errors.New("attachment blob is too large")
	}
	return data, nil
}

// decodeInto is a tiny helper for tests and providers.
func decodeJSON(data []byte, out any) error {
	return json.Unmarshal(data, out)
}
