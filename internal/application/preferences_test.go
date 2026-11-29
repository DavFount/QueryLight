package application

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPreferencesVersionAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences.json")
	defaults := loadOrSavePreferences(path, nil)
	if defaults.Error != nil || defaults.Preferences != (Preferences{1, "rows", 500}) {
		t.Fatalf("unexpected defaults: %+v", defaults)
	}
	chosen := Preferences{1, "statement", 100}
	if saved := loadOrSavePreferences(path, &chosen); saved.Error != nil {
		t.Fatal(saved.Error)
	}
	if loaded := loadOrSavePreferences(path, nil); loaded.Error != nil || loaded.Preferences != chosen {
		t.Fatalf("unexpected preferences: %+v", loaded)
	}
	future := []byte("{\"version\":2,\"sqlMode\":\"rows\",\"pageSize\":250}")
	if err := os.WriteFile(path, future, 0600); err != nil {
		t.Fatal(err)
	}
	if saved := loadOrSavePreferences(path, &chosen); saved.Error == nil {
		t.Fatal("saving over an unknown version should fail")
	}
	if actual, err := os.ReadFile(path); err != nil || string(actual) != string(future) {
		t.Fatalf("unknown version was modified: %s (%v)", actual, err)
	}
}
