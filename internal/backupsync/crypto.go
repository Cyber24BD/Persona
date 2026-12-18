package backupsync

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

const (
	keyDerivationIterations = 100000
	objectMagic             = "PSO1"
	blobMagic               = "PSB1"
	syncKeyMinLen           = 16
	syncKeyMaxLen           = 256
)

// pbkdf2SHA256 implements PBKDF2-HMAC-SHA256 without external dependencies.
func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	if iter < 1 {
		iter = 1
	}
	hashLen := sha256.Size
	blocks := (keyLen + hashLen - 1) / hashLen
	out := make([]byte, 0, blocks*hashLen)
	for block := 1; block <= blocks; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		var idx [4]byte
		binary.BigEndian.PutUint32(idx[:], uint32(block))
		mac.Write(idx[:])
		u := mac.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iter; i++ {
			mac.Reset()
			mac.Write(u)
			u = mac.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

// GenerateSyncKey creates a new random Sync Key in a copy-friendly format.
func GenerateSyncKey() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", errors.New("could not generate a sync key")
	}
	enc := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf)
	groups := make([]string, 0, 8)
	for i := 0; i < len(enc); i += 8 {
		end := i + 8
		if end > len(enc) {
			end = len(enc)
		}
		groups = append(groups, enc[i:end])
	}
	return "PSK1-" + strings.Join(groups, "-"), nil
}

// NormalizeSyncKey validates and trims a user-entered Sync Key.
func NormalizeSyncKey(raw string) (string, error) {
	key := strings.TrimSpace(raw)
	if key == "" {
		return "", errors.New("sync key is required")
	}
	if len(key) < syncKeyMinLen {
		return "", fmt.Errorf("sync key must be at least %d characters", syncKeyMinLen)
	}
	if len(key) > syncKeyMaxLen {
		return "", fmt.Errorf("sync key must be at most %d characters", syncKeyMaxLen)
	}
	for _, r := range key {
		if unicode.IsSpace(r) || unicode.IsControl(r) || r < 33 || r > 126 {
			return "", errors.New("sync key must use printable ASCII characters without spaces")
		}
	}
	return key, nil
}

// DeriveSpaceID returns the public space fingerprint for a Sync Key. It is
// safe to display in the UI and to store in local metadata.
func DeriveSpaceID(syncKey string) string {
	mac := hmac.New(sha256.New, []byte(syncKey))
	mac.Write([]byte("persona-sync-space:v1"))
	sum := mac.Sum(nil)
	return hex.EncodeToString(sum[:16])
}

// DeriveEncryptionKey derives the AES-256-GCM key bound to the space.
func DeriveEncryptionKey(syncKey, spaceID string) []byte {
	salt := []byte("persona-sync-key:v1:" + spaceID)
	return pbkdf2SHA256([]byte(syncKey), salt, keyDerivationIterations, 32)
}

func deterministicUID(kind, value string) string {
	sum := sha256.Sum256([]byte("persona-sync:v1:" + kind + "|" + value))
	return hex.EncodeToString(sum[:16])
}

func deterministicSettingUID(key string) string {
	return deterministicUID("setting", key)
}

func randomUID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", errors.New("could not generate an object id")
	}
	return hex.EncodeToString(buf), nil
}

func encryptBytes(encKey []byte, aad string, plaintext []byte, magic string) ([]byte, error) {
	block, err := aes.NewCipher(encKey)
	if err != nil {
		return nil, errors.New("encryption is unavailable")
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, errors.New("encryption is unavailable")
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, errors.New("could not create an encryption nonce")
	}
	out := make([]byte, 0, len(magic)+len(nonce)+len(plaintext)+gcm.Overhead())
	out = append(out, magic...)
	out = append(out, nonce...)
	return gcm.Seal(out, nonce, plaintext, []byte(aad)), nil
}

func decryptBytes(encKey []byte, aad string, data []byte, magic string) ([]byte, error) {
	if len(data) < len(magic)+12+16 {
		return nil, errors.New("encrypted data is too short")
	}
	if string(data[:len(magic)]) != magic {
		return nil, errors.New("unsupported encrypted data format")
	}
	block, err := aes.NewCipher(encKey)
	if err != nil {
		return nil, errors.New("could not decrypt data")
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, errors.New("could not decrypt data")
	}
	nonceSize := gcm.NonceSize()
	if len(data) < len(magic)+nonceSize+gcm.Overhead() {
		return nil, errors.New("encrypted data is truncated")
	}
	nonce := data[len(magic) : len(magic)+nonceSize]
	ciphertext := data[len(magic)+nonceSize:]
	plain, err := gcm.Open(nil, nonce, ciphertext, []byte(aad))
	if err != nil {
		return nil, errors.New("could not decrypt data: the sync key does not match or the data was tampered with")
	}
	return plain, nil
}

func objectAAD(spaceID, key string) string {
	return "persona-sync-object:v1|" + spaceID + "|" + key
}

func blobAAD(spaceID, sha string) string {
	return "persona-sync-blob:v1|" + spaceID + "|" + sha
}

func encryptObject(encKey []byte, spaceID, key string, plaintext []byte) ([]byte, error) {
	return encryptBytes(encKey, objectAAD(spaceID, key), plaintext, objectMagic)
}

func decryptObject(encKey []byte, spaceID, key string, data []byte) ([]byte, error) {
	return decryptBytes(encKey, objectAAD(spaceID, key), data, objectMagic)
}

func encryptBlob(encKey []byte, spaceID, sha string, data []byte) ([]byte, error) {
	return encryptBytes(encKey, blobAAD(spaceID, sha), data, blobMagic)
}

func decryptBlob(encKey []byte, spaceID, sha string, data []byte) ([]byte, error) {
	return decryptBytes(encKey, blobAAD(spaceID, sha), data, blobMagic)
}

// decodeBase64Payload accepts plain base64 or a data URL.
func decodeBase64Payload(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if i := strings.Index(raw, ";base64,"); i >= 0 {
		raw = raw[i+len(";base64,"):]
	}
	return base64.StdEncoding.DecodeString(raw)
}

func encodeBase64(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}
