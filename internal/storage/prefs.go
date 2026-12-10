package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

const prefsFileName = "ui_prefs.json"

type uiPrefs struct {
	ThemeMode string `json:"theme_mode"`
}

var prefsMu sync.RWMutex

// GetPrefsPath returns the path to the UI preferences file (~/.otool/ui_prefs.json).
func GetPrefsPath() string {
	return filepath.Join(GetConfigDir(), prefsFileName)
}

// LoadThemeMode reads the persisted theme mode ("system", "light", "dark").
// Missing or unreadable files fall back to "system".
func LoadThemeMode() string {
	prefsMu.RLock()
	defer prefsMu.RUnlock()

	data, err := os.ReadFile(GetPrefsPath())
	if err != nil {
		return "system"
	}
	var prefs uiPrefs
	if err := json.Unmarshal(data, &prefs); err != nil || prefs.ThemeMode == "" {
		return "system"
	}
	return prefs.ThemeMode
}

// SaveThemeMode atomically persists the selected theme mode to disk.
func SaveThemeMode(mode string) error {
	prefsMu.Lock()
	defer prefsMu.Unlock()

	dir := GetConfigDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	_ = os.Chmod(dir, 0700)

	data, err := json.MarshalIndent(uiPrefs{ThemeMode: mode}, "", "  ")
	if err != nil {
		return err
	}

	prefsPath := GetPrefsPath()
	tmpPath := prefsPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, prefsPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	_ = os.Chmod(prefsPath, 0600)
	return nil
}
