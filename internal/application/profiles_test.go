package application

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"querylight/internal/credentials"
)

type testVault struct {
	items map[string]string
	err   error
}

func (v *testVault) Get(id string) (string, error) {
	if v.err != nil {
		return "", v.err
	}
	if secret, ok := v.items[id]; ok {
		return secret, nil
	}
	return "", credentials.ErrMissing
}

func (v *testVault) Set(id, secret string) error {
	if v.err != nil {
		return v.err
	}
	v.items[id] = secret
	return nil
}

func (v *testVault) Delete(id string) error {
	if v.err != nil {
		return v.err
	}
	delete(v.items, id)
	return nil
}

func TestSavedProfileSharing(t *testing.T) {
	dir := t.TempDir()
	vault := &testVault{items: map[string]string{}}
	store := &ProfileStore{path: filepath.Join(dir, "settings", "connections.json"), vault: vault}
	profile := ConnectionProfile{Name: "Fixture", Host: "db.example.test", Port: 3306, User: "tester", Database: "fixture", TLS: true}
	const password = "synthetic-test-password"
	saved := store.Save(SaveProfileRequest{Connection: profile, PasswordMode: "remember", Password: password})
	if saved.Error != nil || saved.Profile == nil || !saved.Profile.PasswordSaved {
		t.Fatalf("saving profile failed: %+v", saved.Error)
	}
	id := saved.Profile.ID
	// Reopen metadata as on an app restart.
	store = &ProfileStore{path: store.path, vault: vault}
	cfg, fail := store.savedConfig(id, &profile)
	if fail != nil || cfg.Password != password || cfg.Host != profile.Host || !cfg.TLS {
		t.Fatal("stored profile did not resolve with its password")
	}

	path := filepath.Join(dir, "shared.querylight-connection.json")
	if fail := store.Export(id, path); fail != nil {
		t.Fatal(fail)
	}
	if fail := store.Export(id, path); fail == nil {
		t.Fatal("export overwrote an existing file")
	}
	for _, filename := range []string{path, store.path} {
		data, err := os.ReadFile(filename)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), password) {
			t.Fatal("password was written to JSON")
		}
		if filename == path && (strings.Contains(string(data), id) || strings.Contains(string(data), "password")) {
			t.Fatal("export contained credential references")
		}
	}

	imported := store.Import(path)
	if imported.Error != nil || imported.Profile == nil || imported.Profile.ID == id ||
		imported.Profile.PasswordSaved || imported.Profile.Connection != profile {
		t.Fatal("import did not create a separate password-free profile")
	}
	if removed := store.Delete(id); removed.Error != nil || len(vault.items) != 0 {
		t.Fatalf("deletion failed: %+v", removed.Error)
	}
	if list := store.List(); list.Error != nil || len(list.Profiles) != 1 || list.Profiles[0].ID != imported.Profile.ID {
		t.Fatal("deletion affected the imported profile")
	}
}

func TestSavedPasswordRecovery(t *testing.T) {
	vault := &testVault{items: map[string]string{}}
	store := &ProfileStore{path: filepath.Join(t.TempDir(), "connections.json"), vault: vault}
	profile := ConnectionProfile{Name: "Fixture", Host: "db.example.test", Port: 3306, User: "tester", TLS: true}
	request := SaveProfileRequest{Connection: profile, PasswordMode: "remember", Password: "synthetic"}
	saved := store.Save(request)
	if saved.Error != nil {
		t.Fatal(saved.Error)
	}
	request.ID = saved.Profile.ID
	request.Connection.Host = "other.example.test"
	request.PasswordMode, request.Password = "keep", ""
	if reply := store.Save(request); reply.Error == nil || reply.Error.Code != "credential_target" {
		t.Fatal("kept a password when the destination changed")
	}

	inventory, fail := store.read()
	if fail != nil {
		t.Fatal(fail)
	}
	inventory.Profiles[0].Connection.Host = request.Connection.Host
	if fail := store.write(inventory); fail != nil {
		t.Fatal(fail)
	}
	if _, fail := store.savedConfig(request.ID, nil); fail == nil || fail.Code != "credential_missing" {
		t.Fatal("looked up the original password for a different host")
	}
	inventory.Profiles[0].Connection = profile
	if fail := store.write(inventory); fail != nil {
		t.Fatal(fail)
	}

	for err, code := range map[error]string{
		errors.New("system store locked"): "credential_unavailable",
		credentials.ErrCancelled:          "cancelled",
		credentials.ErrMissing:            "credential_missing",
	} {
		vault.err = err
		if _, fail := store.savedConfig(request.ID, nil); fail == nil || fail.Code != code {
			t.Fatalf("expected safe password failure %s", code)
		}
	}
	vault.err = errors.New("system store locked")
	request.ID, request.PasswordMode, request.Password = "", "remember", "synthetic"
	failed := store.Save(request)
	if failed.Error == nil || failed.Profile == nil || failed.Profile.PasswordSaved {
		t.Fatal("failed vault write did not preserve the password-free profile")
	}
}

func TestImportRejectsPasswordFields(t *testing.T) {
	dir := t.TempDir()
	store := &ProfileStore{path: filepath.Join(dir, "connections.json"), vault: &testVault{}}
	path := filepath.Join(dir, "shared.json")
	if err := os.WriteFile(path, []byte(`{"format":"querylight-connection","version":1,"connection":{"name":"fixture","host":"127.0.0.1","port":3306,"user":"local","database":"","tls":true,"password":"synthetic"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if reply := store.Import(path); reply.Error == nil || reply.Profile != nil {
		t.Fatal("accepted an import containing a password")
	}
}
