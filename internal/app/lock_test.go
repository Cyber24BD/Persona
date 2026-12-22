package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"persona/internal/secrets"
)

func newLockRuntime(t *testing.T) *Runtime {
	t.Helper()
	rt, err := Start(Config{DataDirOverride: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Close() })
	rt.Secrets = secrets.NewFallback(filepath.Join(rt.Paths.DataDir, "test-secrets.fallback"))
	return rt
}

func TestAppLockEnableUnlockAndRateLimit(t *testing.T) {
	rt := newLockRuntime(t)
	st, err := rt.LockStatus()
	if err != nil {
		t.Fatal(err)
	}
	if st.Enabled || st.Locked || st.AutoLockMinutes != 5 {
		t.Fatalf("initial status = %+v", st)
	}
	if st, err = rt.SetAppPin("", "4729"); err != nil {
		t.Fatal(err)
	}
	if !st.Enabled || st.Locked {
		t.Fatalf("after enable = %+v", st)
	}
	// The stored secret must be a salted hash, never the PIN.
	raw, err := rt.Secrets.Get("app_lock")
	if err != nil {
		t.Fatal(err)
	}
	if raw == "" || strings.Contains(raw, "4729") {
		t.Fatalf("secret should not contain the raw PIN: %q", raw)
	}
	if st, err = rt.LockApp(); err != nil || !st.Locked {
		t.Fatalf("lock = %+v, err = %v", st, err)
	}
	res, err := rt.VerifyAppPin("0000")
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.Message == "" {
		t.Fatalf("wrong pin result = %+v", res)
	}
	res, err = rt.VerifyAppPin("4729")
	if err != nil || !res.OK || res.Status.Locked {
		t.Fatalf("correct pin result = %+v, err = %v", res, err)
	}
	// Re-lock and fail five times to trigger the lockout.
	_, _ = rt.LockApp()
	for i := 0; i < appLockMaxAttempts; i++ {
		res, err = rt.VerifyAppPin("11111")
		if err != nil {
			t.Fatal(err)
		}
	}
	if res.OK || !strings.Contains(res.Message, "too many attempts") || res.RetryAfter <= 0 {
		t.Fatalf("lockout result = %+v", res)
	}
	res, _ = rt.VerifyAppPin("4729")
	if res.OK {
		t.Fatal("correct PIN must be refused during lockout")
	}
	// Simulate lockout expiry.
	rt.lockUntil = time.Time{}
	res, _ = rt.VerifyAppPin("4729")
	if !res.OK {
		t.Fatalf("correct PIN after lockout should unlock: %+v", res)
	}
}

func TestAppLockPinValidationChangeAndClear(t *testing.T) {
	rt := newLockRuntime(t)
	for _, bad := range []string{"", "123", "abcdef", "1234", "1111", "987654", "12a4", "1234567890123"} {
		if _, err := rt.SetAppPin("", bad); err == nil {
			t.Errorf("PIN %q should be rejected", bad)
		}
	}
	if _, err := rt.SetAppPin("", "4826"); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.SetAppPin("0000", "9361"); err == nil {
		t.Fatal("changing PIN with wrong current PIN should fail")
	}
	if _, err := rt.SetAppPin("4826", "5937"); err != nil {
		t.Fatal(err)
	}
	_, _ = rt.LockApp()
	if res, _ := rt.VerifyAppPin("4826"); res.OK {
		t.Fatal("old PIN should no longer work")
	}
	if res, _ := rt.VerifyAppPin("5937"); !res.OK {
		t.Fatalf("new PIN should work: %+v", res)
	}
	if _, err := rt.ClearAppPin("0000"); err == nil {
		t.Fatal("clearing with wrong PIN should fail")
	}
	st, err := rt.ClearAppPin("5937")
	if err != nil {
		t.Fatal(err)
	}
	if st.Enabled || st.Locked {
		t.Fatalf("after clear = %+v", st)
	}
}

func TestAppLockTimeout(t *testing.T) {
	rt := newLockRuntime(t)
	if _, err := rt.SetAppLockTimeout(7); err == nil {
		t.Fatal("expected an invalid timeout to be rejected")
	}
	st, err := rt.SetAppLockTimeout(30)
	if err != nil {
		t.Fatal(err)
	}
	if st.AutoLockMinutes != 30 {
		t.Fatalf("timeout = %d", st.AutoLockMinutes)
	}
	if _, err := rt.SetAppLockTimeout(0); err != nil {
		t.Fatal(err)
	}
	st, _ = rt.LockStatus()
	if st.AutoLockMinutes != 0 {
		t.Fatalf("timeout = %d, want 0", st.AutoLockMinutes)
	}
}
