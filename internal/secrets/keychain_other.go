//go:build !darwin

package secrets

// Keychain rejects non-macOS systems before it builds an item.
func newSecurityItem(string, string) keychainItem { return nil }
