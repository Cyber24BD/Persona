package app

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	appLockSecretKey      = "app_lock"
	appLockTimeoutSetting = "app_lock_timeout"
	appLockIterations     = 100000
	appLockSaltBytes      = 16
	appLockKeyBytes       = 32
	appLockMaxAttempts    = 5
	appLockLockoutSeconds = 30
)

var appLockTimeouts = map[int]bool{0: true, 1: true, 5: true, 15: true, 30: true, 60: true}

// LockStatus is the current app lock state for the UI.
type LockStatus struct {
	Enabled         bool   `json:"enabled"`
	Locked          bool   `json:"locked"`
	AutoLockMinutes int    `json:"autoLockMinutes"`
	FailedAttempts  int    `json:"failedAttempts"`
	RetryAfter      int    `json:"retryAfter"`
}

// UnlockResult reports one PIN verification attempt.
type UnlockResult struct {
	OK         bool       `json:"ok"`
	Message    string     `json:"message"`
	RetryAfter int        `json:"retryAfter"`
	Status     LockStatus `json:"status"`
}

type appLockRecord struct {
	Version    int    `json:"v"`
	Iterations int    `json:"iterations"`
	Salt       string `json:"salt"`
	Hash       string `json:"hash"`
}

// Status returns whether app lock is enabled, locked, and its timeout.
func (rt *Runtime) LockStatus() (LockStatus, error) {
	minutes := 5
	if raw, ok, _ := rt.Store.GetSetting(appLockTimeoutSetting); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && appLockTimeouts[n] {
			minutes = n
		}
	}
	rec, enabled, err := rt.readAppLock()
	if err != nil {
		return LockStatus{}, err
	}
	_ = rec
	rt.lockMu.Lock()
	defer rt.lockMu.Unlock()
	status := LockStatus{Enabled: enabled, AutoLockMinutes: minutes, FailedAttempts: rt.lockFailed}
	if enabled {
		status.Locked = !rt.lockUnlocked
	}
	if !rt.lockUntil.IsZero() && time.Now().Before(rt.lockUntil) {
		status.RetryAfter = int(time.Until(rt.lockUntil).Seconds()) + 1
	}
	if status.RetryAfter < 0 {
		status.RetryAfter = 0
	}
	return status, nil
}

// SetAppPin enables app lock or changes the PIN. When app lock is already
// enabled, the current PIN is required.
func (rt *Runtime) SetAppPin(currentPin, newPin string) (LockStatus, error) {
	newPin = strings.TrimSpace(newPin)
	if err := validatePin(newPin); err != nil {
		return LockStatus{}, err
	}
	_, enabled, err := rt.readAppLock()
	if err != nil {
		return LockStatus{}, err
	}
	rt.lockMu.Lock()
	if rt.lockoutActiveLocked() {
		retry := int(time.Until(rt.lockUntil).Seconds()) + 1
		rt.lockMu.Unlock()
		return LockStatus{}, fmt.Errorf("too many attempts; try again in %ds", retry)
	}
	rt.lockMu.Unlock()
	if enabled {
		if err := rt.verifyAppPin(currentPin); err != nil {
			return LockStatus{}, err
		}
	}
	salt := make([]byte, appLockSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return LockStatus{}, errors.New("could not generate a secure PIN salt")
	}
	hash := pbkdf2SHA256([]byte(newPin), salt, appLockIterations, appLockKeyBytes)
	rec := appLockRecord{
		Version:    1,
		Iterations: appLockIterations,
		Salt:       base64.RawStdEncoding.EncodeToString(salt),
		Hash:       base64.RawStdEncoding.EncodeToString(hash),
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return LockStatus{}, errors.New("could not prepare the app lock")
	}
	if err := rt.Secrets.Set(appLockSecretKey, string(raw)); err != nil {
		return LockStatus{}, errors.New("could not store the app lock securely")
	}
	rt.lockMu.Lock()
	rt.lockFailed = 0
	rt.lockUntil = time.Time{}
	rt.lockUnlocked = true
	rt.lockMu.Unlock()
	return rt.LockStatus()
}

// VerifyAppPin checks a PIN and unlocks the app when correct.
func (rt *Runtime) VerifyAppPin(pin string) (UnlockResult, error) {
	status, err := rt.LockStatus()
	if err != nil {
		return UnlockResult{}, err
	}
	if !status.Enabled {
		return UnlockResult{OK: true, Status: status}, nil
	}
	if !status.Locked {
		return UnlockResult{OK: true, Status: status}, nil
	}
	if err := rt.verifyAppPin(pin); err != nil {
		status, _ = rt.LockStatus()
		res := UnlockResult{OK: false, Message: err.Error(), Status: status}
		if strings.HasPrefix(err.Error(), "too many attempts") {
			res.RetryAfter = status.RetryAfter
		}
		return res, nil
	}
	rt.lockMu.Lock()
	rt.lockUnlocked = true
	rt.lockFailed = 0
	rt.lockUntil = time.Time{}
	rt.lockMu.Unlock()
	status, err = rt.LockStatus()
	if err != nil {
		return UnlockResult{}, err
	}
	return UnlockResult{OK: true, Status: status}, nil
}

// LockApp locks the app immediately when app lock is enabled.
func (rt *Runtime) LockApp() (LockStatus, error) {
	_, enabled, err := rt.readAppLock()
	if err != nil {
		return LockStatus{}, err
	}
	rt.lockMu.Lock()
	if enabled {
		rt.lockUnlocked = false
	}
	rt.lockMu.Unlock()
	return rt.LockStatus()
}

// ClearAppPin disables app lock. The current PIN is required when enabled.
func (rt *Runtime) ClearAppPin(currentPin string) (LockStatus, error) {
	_, enabled, err := rt.readAppLock()
	if err != nil {
		return LockStatus{}, err
	}
	if enabled {
		if err := rt.verifyAppPin(currentPin); err != nil {
			return LockStatus{}, err
		}
	}
	if err := rt.Secrets.Delete(appLockSecretKey); err != nil {
		return LockStatus{}, errors.New("could not remove the app lock")
	}
	rt.lockMu.Lock()
	rt.lockFailed = 0
	rt.lockUntil = time.Time{}
	rt.lockUnlocked = true
	rt.lockMu.Unlock()
	return rt.LockStatus()
}

// SetAppLockTimeout stores the idle auto-lock timeout (0 = manual lock only).
func (rt *Runtime) SetAppLockTimeout(minutes int) (LockStatus, error) {
	if !appLockTimeouts[minutes] {
		return LockStatus{}, errors.New("auto-lock must be off, 1, 5, 15, 30 or 60 minutes")
	}
	if err := rt.Store.SetSetting(appLockTimeoutSetting, strconv.Itoa(minutes)); err != nil {
		return LockStatus{}, err
	}
	return rt.LockStatus()
}

func (rt *Runtime) readAppLock() (appLockRecord, bool, error) {
	raw, err := rt.Secrets.Get(appLockSecretKey)
	if err != nil {
		return appLockRecord{}, false, errors.New("could not read the app lock")
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return appLockRecord{}, false, nil
	}
	var rec appLockRecord
	if err := json.Unmarshal([]byte(raw), &rec); err != nil {
		return appLockRecord{}, false, errors.New("app lock data is invalid")
	}
	if rec.Version != 1 || rec.Iterations < 10000 || rec.Iterations > 1000000 || rec.Salt == "" || rec.Hash == "" {
		return appLockRecord{}, false, errors.New("app lock data is invalid")
	}
	return rec, true, nil
}

func (rt *Runtime) verifyAppPin(pin string) error {
	pin = strings.TrimSpace(pin)
	rec, enabled, err := rt.readAppLock()
	if err != nil {
		return err
	}
	if !enabled {
		return nil
	}
	rt.lockMu.Lock()
	if rt.lockoutActiveLocked() {
		retry := int(time.Until(rt.lockUntil).Seconds()) + 1
		rt.lockMu.Unlock()
		return fmt.Errorf("too many attempts; try again in %ds", retry)
	}
	rt.lockMu.Unlock()

	salt, err := base64.RawStdEncoding.DecodeString(rec.Salt)
	if err != nil {
		return errors.New("app lock data is invalid")
	}
	want, err := base64.RawStdEncoding.DecodeString(rec.Hash)
	if err != nil || len(want) == 0 {
		return errors.New("app lock data is invalid")
	}
	got := pbkdf2SHA256([]byte(pin), salt, rec.Iterations, len(want))
	if subtle.ConstantTimeCompare(got, want) == 1 {
		rt.lockMu.Lock()
		rt.lockFailed = 0
		rt.lockUntil = time.Time{}
		rt.lockMu.Unlock()
		return nil
	}

	rt.lockMu.Lock()
	defer rt.lockMu.Unlock()
	rt.lockFailed++
	if rt.lockFailed >= appLockMaxAttempts {
		rt.lockFailed = 0
		rt.lockUntil = time.Now().Add(appLockLockoutSeconds * time.Second)
		return fmt.Errorf("too many attempts; try again in %ds", appLockLockoutSeconds)
	}
	return errors.New("incorrect PIN")
}

func (rt *Runtime) lockoutActiveLocked() bool {
	if rt.lockUntil.IsZero() {
		return false
	}
	if time.Now().After(rt.lockUntil) {
		rt.lockUntil = time.Time{}
		return false
	}
	return true
}

func validatePin(pin string) error {
	if len(pin) < 4 || len(pin) > 12 {
		return errors.New("PIN must be 4 to 12 digits")
	}
	for _, r := range pin {
		if r < '0' || r > '9' {
			return errors.New("PIN must contain only digits")
		}
	}
	if weakPin(pin) {
		return errors.New("choose a stronger PIN (avoid 1234, 0000 or repeated digits)")
	}
	return nil
}

func weakPin(pin string) bool {
	if len(pin) == 0 {
		return true
	}
	allSame := true
	ascending := true
	descending := true
	for i := 1; i < len(pin); i++ {
		if pin[i] != pin[0] {
			allSame = false
		}
		if pin[i] != pin[i-1]+1 {
			ascending = false
		}
		if pin[i] != pin[i-1]-1 {
			descending = false
		}
	}
	if allSame || ascending || descending {
		return true
	}
	switch pin {
	case "1212", "2121", "1122", "2580", "0852", "1357", "2468", "1590", "1230":
		return true
	}
	return false
}

// pbkdf2SHA256 is the RFC 8018 PBKDF2-HMAC-SHA256 derivation with one block
// to avoid pulling another dependency into the app core.
func pbkdf2SHA256(password, salt []byte, iterations, keyLen int) []byte {
	prf := hmac.New(sha256.New, password)
	hashLen := prf.Size()
	blocks := (keyLen + hashLen - 1) / hashLen
	dk := make([]byte, 0, blocks*hashLen)
	var counter [4]byte
	for block := 1; block <= blocks; block++ {
		prf.Reset()
		_, _ = prf.Write(salt)
		counter[0] = byte(block >> 24)
		counter[1] = byte(block >> 16)
		counter[2] = byte(block >> 8)
		counter[3] = byte(block)
		_, _ = prf.Write(counter[:])
		u := prf.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iterations; i++ {
			prf.Reset()
			_, _ = prf.Write(u)
			u = prf.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}
