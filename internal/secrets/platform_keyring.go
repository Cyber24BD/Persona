//go:build !android

package secrets

import keyring "github.com/zalando/go-keyring"

// Desktop platforms use the OS keychain through go-keyring (Windows Credential
// Manager, macOS Keychain, Linux Secret Service via D-Bus).
func secureGet(key string) (string, bool, error) {
	v, err := keyring.Get(serviceName, key)
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

func secureSet(key, value string) error {
	return keyring.Set(serviceName, key, value)
}

func secureDelete(key string) error {
	return keyring.Delete(serviceName, key)
}
