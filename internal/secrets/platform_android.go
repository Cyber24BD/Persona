//go:build android

package secrets

import "github.com/wailsapp/wails/v3/pkg/application"

// Android uses Keystore-backed EncryptedSharedPreferences through the Wails
// native bridge. If it is unavailable (for example on an API level without
// AndroidX Security support), the shared Store falls back to its 0600 file.
func secureGet(key string) (string, bool, error) {
	value, found, err := application.Mobile.SecureGet(key)
	if err != nil {
		return "", false, err
	}
	return value, found, nil
}

func secureSet(key, value string) error {
	return application.Mobile.SecureSet(key, value)
}

func secureDelete(key string) error {
	return application.Mobile.SecureDelete(key)
}
