package backupsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const (
	maxObjectPayloadBytes = 8 << 20   // encrypted row object limit
	maxBlobBytes          = 26 << 20  // encrypted attachment blob limit
	maxListResponseBytes  = 128 << 20 // object listing limit
	maxProviderErrorBytes = 4 << 10
	maxBlobFetchBytes     = 28 << 20
	defaultHTTPTimeout    = 45 * time.Second
)

// ErrConflict is returned by a Remote when a conditional PutObject fails
// because the object changed (or appeared) since it was listed.
var ErrConflict = errors.New("sync object changed on the remote")

// ErrNotConfigured is returned when sync credentials or provider settings are
// incomplete.
var ErrNotConfigured = errors.New("cloud sync is not configured yet")

// httpStatusError is a sanitized provider error. Response bodies are truncated
// and never include request headers or credentials.
type httpStatusError struct {
	Provider string
	Op       string
	Status   int
	Detail   string
}

func (e *httpStatusError) Error() string {
	msg := fmt.Sprintf("%s %s failed (HTTP %d)", e.Provider, e.Op, e.Status)
	if e.Detail != "" {
		msg += ": " + e.Detail
	}
	return msg
}

func friendlyHTTPMessage(status int, detail string) string {
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return "authentication failed - check the API key and security rules"
	}
	if status == http.StatusNotFound {
		return "not found - check the project URL, tables/buckets and setup instructions"
	}
	return detail
}

func sanitizeBody(raw []byte) string {
	if len(raw) > maxProviderErrorBytes {
		raw = raw[:maxProviderErrorBytes]
	}
	s := string(raw)
	var b strings.Builder
	lastSpace := false
	for _, r := range s {
		if r == '\n' || r == '\r' || r == '\t' || r == ' ' {
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		if r < 32 || r == 127 || r > 126 {
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}
	out := strings.TrimSpace(b.String())
	if len(out) > 300 {
		out = out[:300] + "..."
	}
	return out
}

func readLimitedResponse(resp *http.Response, limit int64) ([]byte, error) {
	if resp.Body == nil {
		return nil, nil
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("provider response is larger than the allowed limit")
	}
	return data, nil
}

// Remote is the storage protocol shared by provider adapters and test fakes.
// PutObject must enforce compare-and-swap:
//   - ifVersion == "" requires that key does not exist yet
//   - ifVersion != "" requires that key currently has that version
//
// It returns the new version string. Payload and blob bytes are already
// encrypted by the sync engine; adapters treat them as opaque bytes.
type Remote interface {
	Provider() string
	ListObjects(ctx context.Context) ([]RemoteObject, error)
	PutObject(ctx context.Context, key string, payload []byte, ifVersion string) (string, error)
	HasBlob(ctx context.Context, sha string) (bool, error)
	PutBlob(ctx context.Context, sha string, data []byte) error
	GetBlob(ctx context.Context, sha string) ([]byte, error)
}

// RemoteConfig holds resolved provider configuration for building a Remote.
type RemoteConfig struct {
	Provider          string
	SupabaseURL       string
	SupabaseAnonKey   string
	FirebaseProjectID string
	FirebaseBucket    string
	FirebaseAPIKey    string
}

// FirebaseEndpoints allows tests to point the Firebase adapter at local test
// servers. Production uses the default Google endpoints.
type FirebaseEndpoints struct {
	Identity  string
	Firestore string
	Storage   string
}

func defaultFirebaseEndpoints(projectID, bucket string) FirebaseEndpoints {
	return FirebaseEndpoints{
		Identity:  "https://identitytoolkit.googleapis.com/v1",
		Firestore: "https://firestore.googleapis.com/v1/projects/" + url.PathEscape(projectID) + "/databases/(default)/documents",
		Storage:   "https://firebasestorage.googleapis.com/v0/b/" + url.PathEscape(bucket) + "/o",
	}
}

func newHTTPClient() *http.Client {
	return &http.Client{Timeout: defaultHTTPTimeout}
}

// --- validation ---

var (
	projectIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,62}[a-z0-9]$`)
	bucketRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,118}[a-z0-9]$`)
	secretKeyRe = regexp.MustCompile(`^[!-~]{8,1000}$`)
	shaRe       = regexp.MustCompile(`^[a-f0-9]{64}$`)
	blobIDRe    = regexp.MustCompile(`^[a-f0-9]{32}/[a-f0-9]{64}$`)
)

func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" || h == "127.0.0.1" || h == "::1" || h == "[::1]" {
		return true
	}
	if ip := net.ParseIP(strings.Trim(h, "[]")); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// NormalizeSupabaseURL validates a Supabase project URL. HTTPS is required,
// except for loopback hosts which are allowed for local testing.
func NormalizeSupabaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("Supabase project URL is required")
	}
	if len(raw) > 2048 {
		return "", errors.New("Supabase project URL is too long")
	}
	for _, r := range raw {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return "", errors.New("Supabase project URL contains invalid characters")
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", errors.New("Supabase project URL is not valid")
	}
	if u.User != nil {
		return "", errors.New("Supabase project URL must not contain credentials")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("Supabase project URL must not include a query or fragment")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && !(scheme == "http" && isLoopbackHost(u.Hostname())) {
		return "", errors.New("Supabase project URL must use https (http is only allowed for localhost testing)")
	}
	path := strings.TrimRight(u.Path, "/")
	if strings.HasSuffix(strings.ToLower(path), "/rest/v1") {
		path = path[:len(path)-len("/rest/v1")]
	}
	u.Scheme = scheme
	u.Path = path
	u.RawPath = ""
	return strings.TrimRight(u.String(), "/"), nil
}

// ValidateSupabaseKey checks the Supabase anon/publishable key format.
func ValidateSupabaseKey(key string) error {
	key = strings.TrimSpace(key)
	if len(key) > 4096 || !secretKeyRe.MatchString(key) {
		return errors.New("Supabase anon key is required and must be a single line of printable characters")
	}
	return nil
}

// ValidateFirebaseProjectID checks a Firebase project id.
func ValidateFirebaseProjectID(projectID string) error {
	if !projectIDRe.MatchString(projectID) {
		return errors.New("Firebase project id must be 5-64 lowercase letters, digits or hyphens")
	}
	return nil
}

// NormalizeFirebaseBucket validates the Storage bucket name, defaulting to
// <projectId>.appspot.com when empty.
func NormalizeFirebaseBucket(bucket, projectID string) (string, error) {
	bucket = strings.ToLower(strings.TrimSpace(bucket))
	if bucket == "" {
		bucket = strings.ToLower(strings.TrimSpace(projectID)) + ".appspot.com"
	}
	if !bucketRe.MatchString(bucket) || strings.Contains(bucket, "..") {
		return "", errors.New("Firebase storage bucket is not valid")
	}
	return bucket, nil
}

// ValidateFirebaseAPIKey checks the Firebase Web API key format.
func ValidateFirebaseAPIKey(key string) error {
	key = strings.TrimSpace(key)
	if len(key) > 4096 || !secretKeyRe.MatchString(key) {
		return errors.New("Firebase web API key is required and must be a single line of printable characters")
	}
	return nil
}

// ValidateRemoteConfig validates resolved provider configuration.
func ValidateRemoteConfig(cfg RemoteConfig) (RemoteConfig, error) {
	cfg.Provider = strings.ToLower(strings.TrimSpace(cfg.Provider))
	switch cfg.Provider {
	case ProviderSupabase:
		u, err := NormalizeSupabaseURL(cfg.SupabaseURL)
		if err != nil {
			return cfg, err
		}
		cfg.SupabaseURL = u
		cfg.SupabaseAnonKey = strings.TrimSpace(cfg.SupabaseAnonKey)
		if err := ValidateSupabaseKey(cfg.SupabaseAnonKey); err != nil {
			return cfg, err
		}
	case ProviderFirebase:
		cfg.FirebaseProjectID = strings.ToLower(strings.TrimSpace(cfg.FirebaseProjectID))
		if err := ValidateFirebaseProjectID(cfg.FirebaseProjectID); err != nil {
			return cfg, err
		}
		b, err := NormalizeFirebaseBucket(cfg.FirebaseBucket, cfg.FirebaseProjectID)
		if err != nil {
			return cfg, err
		}
		cfg.FirebaseBucket = b
		cfg.FirebaseAPIKey = strings.TrimSpace(cfg.FirebaseAPIKey)
		if err := ValidateFirebaseAPIKey(cfg.FirebaseAPIKey); err != nil {
			return cfg, err
		}
	default:
		return cfg, errors.New("choose Supabase or Firebase as the sync provider")
	}
	return cfg, nil
}

// --- HTTP helper ---

func doJSONRequest(ctx context.Context, client *http.Client, provider, op, method, endpoint string, headers map[string]string, body any, limit int64) ([]byte, int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, 0, &httpStatusError{Provider: provider, Op: op, Status: 0, Detail: "invalid request"}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		return nil, 0, &httpStatusError{Provider: provider, Op: op, Status: 0, Detail: "network request failed"}
	}
	if limit <= 0 || limit > maxListResponseBytes {
		limit = maxListResponseBytes
	}
	data, readErr := readLimitedResponse(resp, limit)
	if readErr != nil {
		return nil, resp.StatusCode, readErr
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return data, resp.StatusCode, &httpStatusError{Provider: provider, Op: op, Status: resp.StatusCode, Detail: friendlyHTTPMessage(resp.StatusCode, sanitizeBody(data))}
	}
	return data, resp.StatusCode, nil
}
