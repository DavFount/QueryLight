package application

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gofrs/flock"
	"github.com/google/uuid"
	"querylight/internal/credentials"
)

const (
	maxProfiles     = 128
	maxProfileFile  = 8 * 1024
	maxProfileStore = 1024 * 1024
	profileVersion  = 1
	profileFormat   = "querylight-connection"
)

// ConnectionProfile is also the allowlist for portable connection files.
type ConnectionProfile struct {
	Engine   string `json:"engine,omitempty"`
	Name     string `json:"name"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Database string `json:"database"`
	TLS      bool   `json:"tls"`
}

type SavedProfile struct {
	ID            string            `json:"id"`
	Connection    ConnectionProfile `json:"connection"`
	PasswordSaved bool              `json:"passwordSaved"`
}

type SaveProfileRequest struct {
	ID           string            `json:"id"`
	Connection   ConnectionProfile `json:"connection"`
	PasswordMode string            `json:"passwordMode"`
	Password     string            `json:"password"`
}

type ProfileReply struct {
	Profile   *SavedProfile `json:"profile"`
	Error     *Failure      `json:"error"`
	Cancelled bool          `json:"cancelled"`
}

type ProfilesReply struct {
	Profiles []SavedProfile `json:"profiles"`
	Error    *Failure       `json:"error"`
}

type profileFile struct {
	Format     string            `json:"format"`
	Version    int               `json:"version"`
	Connection ConnectionProfile `json:"connection"`
}

type profileInventory struct {
	Version  int            `json:"version"`
	Profiles []SavedProfile `json:"profiles"`
}

type ProfileStore struct {
	path  string
	vault credentials.Vault
}

func NewProfileStore() *ProfileStore {
	root, err := os.UserConfigDir()
	if err != nil {
		return &ProfileStore{}
	}
	return &ProfileStore{path: filepath.Join(root, "Querylight", "connections.json"), vault: credentials.SystemVault{}}
}

func (s *ProfileStore) List() ProfilesReply {
	unlock, fail := s.lock()
	if fail != nil {
		return ProfilesReply{Error: fail}
	}
	defer unlock()
	inventory, fail := s.read()
	return ProfilesReply{Profiles: inventory.Profiles, Error: fail}
}

func (s *ProfileStore) Save(req SaveProfileRequest) ProfileReply {
	profile, ok := normalizedProfile(req.Connection)
	if !ok {
		return ProfileReply{Error: failure("validation", "Enter a supported engine and valid connection settings. PostgreSQL requires a database name.")}
	}
	switch req.PasswordMode {
	case "remember":
		if req.Password == "" || len(req.Password) > credentials.MaxPasswordBytes || !utf8.ValidString(req.Password) {
			return ProfileReply{Error: failure("validation", "Enter a password up to 2,560 UTF-8 bytes to save it.")}
		}
	case "keep", "forget":
		if req.Password != "" {
			return ProfileReply{Error: failure("validation", "Select Remember password before saving an entered password.")}
		}
	default:
		return ProfileReply{Error: failure("validation", "Choose how to save the password.")}
	}

	unlock, fail := s.lock()
	if fail != nil {
		return ProfileReply{Error: fail}
	}
	defer unlock()
	inventory, fail := s.read()
	if fail != nil {
		return ProfileReply{Error: fail}
	}

	i := findProfile(inventory.Profiles, req.ID)
	var old SavedProfile
	if req.ID != "" {
		if i < 0 {
			return ProfileReply{Error: missingProfile()}
		}
		old = inventory.Profiles[i]
	} else {
		if len(inventory.Profiles) >= maxProfiles {
			return ProfileReply{Error: failure("limit", "Remove a saved connection before adding another (maximum 128).")}
		}
		old.ID = uuid.NewString()
	}
	sameTarget := passwordAccount(old.ID, old.Connection) == passwordAccount(old.ID, profile)
	if old.PasswordSaved && !sameTarget && req.PasswordMode == "keep" {
		return ProfileReply{Error: failure("credential_target", "The connection’s password destination changed. Enter a password to remember it, or clear Remember password.")}
	}

	saved := SavedProfile{ID: old.ID, Connection: profile, PasswordSaved: old.PasswordSaved}
	if old.PasswordSaved && (!sameTarget || req.PasswordMode == "forget") {
		if err := s.vault.Delete(passwordAccount(old.ID, old.Connection)); err != nil && !errors.Is(err, credentials.ErrMissing) {
			return ProfileReply{Error: credentialFailure(err)}
		}
		saved.PasswordSaved = false
	}
	// Persist the reference before writing to the vault. A failed or interrupted
	// vault write leaves a recoverable missing password, never an untracked item.
	saved.PasswordSaved = saved.PasswordSaved || req.PasswordMode == "remember"
	if i < 0 {
		inventory.Profiles = append(inventory.Profiles, saved)
	} else {
		inventory.Profiles[i] = saved
	}
	if fail = s.write(inventory); fail != nil {
		return ProfileReply{Error: fail}
	}
	if req.PasswordMode == "remember" {
		if err := s.vault.Set(passwordAccount(saved.ID, saved.Connection), req.Password); err != nil {
			fail := credentialFailure(err)
			fail.Message = "Connection profile saved. The password could not be saved. " + fail.Message
			if !old.PasswordSaved || !sameTarget {
				saved.PasswordSaved = false
				inventory.Profiles[findProfile(inventory.Profiles, saved.ID)] = saved
				if s.write(inventory) != nil {
					saved.PasswordSaved = true
				}
			}
			return ProfileReply{Profile: &saved, Error: fail}
		}
	}
	return ProfileReply{Profile: &saved}
}

func (s *ProfileStore) Delete(id string) ActionReply {
	unlock, fail := s.lock()
	if fail != nil {
		return ActionReply{Error: fail}
	}
	defer unlock()
	inventory, fail := s.read()
	if fail != nil {
		return ActionReply{Error: fail}
	}
	i := findProfile(inventory.Profiles, id)
	if i < 0 {
		return ActionReply{Error: missingProfile()}
	}
	profile := inventory.Profiles[i]
	if profile.PasswordSaved {
		if err := s.vault.Delete(passwordAccount(profile.ID, profile.Connection)); err != nil && !errors.Is(err, credentials.ErrMissing) {
			return ActionReply{Error: credentialFailure(err)}
		}
	}
	inventory.Profiles = slices.Delete(inventory.Profiles, i, i+1)
	return ActionReply{Error: s.write(inventory)}
}

// ConnectSaved resolves both the destination and the password under the same
// lock. The caller’s expected settings are checked against the saved destination.
func (s *ProfileStore) ConnectSaved(service *Service, id string, expected ConnectionProfile, testOnly bool) ConnectionReply {
	config, fail := s.savedConfig(id, &expected)
	if fail != nil {
		return ConnectionReply{Error: fail}
	}
	return service.Connect(config, testOnly)
}

func (s *ProfileStore) savedConfig(id string, expected *ConnectionProfile) (ConnectionConfig, *Failure) {
	unlock, fail := s.lock()
	if fail != nil {
		return ConnectionConfig{}, fail
	}
	defer unlock()
	inventory, fail := s.read()
	if fail != nil {
		return ConnectionConfig{}, fail
	}
	i := findProfile(inventory.Profiles, id)
	if i < 0 {
		return ConnectionConfig{}, missingProfile()
	}
	saved := inventory.Profiles[i]
	p := saved.Connection
	if expected != nil {
		e, ok := normalizedProfile(*expected)
		actual, _ := normalizedProfile(p)
		if !ok || actual != e {
			return ConnectionConfig{}, failure("profile_changed", "This saved connection changed. Reload it before connecting.")
		}
	}
	config := ConnectionConfig{Engine: p.Engine, Name: p.Name, Host: p.Host, Port: p.Port, User: p.User, Database: p.Database, TLS: p.TLS}
	if saved.PasswordSaved {
		password, err := s.vault.Get(passwordAccount(saved.ID, saved.Connection))
		if err != nil {
			return ConnectionConfig{}, credentialFailure(err)
		}
		config.Password = password
	}
	return config, nil
}

func (s *ProfileStore) Export(id, path string) *Failure {
	unlock, fail := s.lock()
	if fail != nil {
		return fail
	}
	defer unlock()
	inventory, fail := s.read()
	if fail != nil {
		return fail
	}
	i := findProfile(inventory.Profiles, id)
	if i < 0 {
		return missingProfile()
	}
	file := profileFile{Format: profileFormat, Version: profileVersion, Connection: inventory.Profiles[i].Connection}
	if err := writeExport(path, file); err != nil {
		if errors.Is(err, os.ErrExist) {
			return failure("export", "A file with that name already exists. Choose a new filename.")
		}
		return failure("export", "Could not write the connection file. Check the destination and permissions.")
	}
	return nil
}

func (s *ProfileStore) Import(path string) ProfileReply {
	file := profileFile{Connection: ConnectionProfile{TLS: true}}
	if err := readJSON(path, maxProfileFile, &file); err != nil || file.Format != profileFormat || file.Version != profileVersion {
		return ProfileReply{Error: failure("import", "Choose a valid Querylight connection file containing only connection settings.")}
	}
	return s.Save(SaveProfileRequest{Connection: file.Connection, PasswordMode: "forget"})
}

func normalizedProfile(p ConnectionProfile) (ConnectionProfile, bool) {
	p.Name = strings.TrimSpace(p.Name)
	p.Host = strings.TrimSpace(p.Host)
	if p.Engine == engineMySQL {
		p.Engine = ""
	}
	switch p.Engine {
	case "":
	case enginePostgres:
		if p.Database == "" || strings.ContainsAny(p.Host, "/\\,") {
			return p, false
		}
	default:
		return p, false
	}
	if p.Name == "" {
		p.Name = p.Host
	}
	for _, value := range []string{p.Name, p.Host, p.User, p.Database} {
		if !utf8.ValidString(value) || strings.ContainsAny(value, "\x00\r\n") {
			return p, false
		}
	}
	return p, p.Host != "" && len(p.Host) <= 255 && p.Port >= 1 && p.Port <= 65535 &&
		strings.TrimSpace(p.User) != "" && len(p.User) <= 256 && len(p.Database) <= 256 && len(p.Name) <= 255
}

// Tie OS credential lookup to its destination, including verified TLS.
func passwordAccount(id string, p ConnectionProfile) string {
	identity := fmt.Sprintf("%q:%d:%q:%t", p.Host, p.Port, p.User, p.TLS)
	if p.Engine == enginePostgres {
		identity += fmt.Sprintf(":%q:%q", p.Engine, p.Database)
	}
	return fmt.Sprintf("%s/%x", id, sha256.Sum256([]byte(identity)))
}

func findProfile(profiles []SavedProfile, id string) int {
	return slices.IndexFunc(profiles, func(p SavedProfile) bool { return p.ID == id })
}

func missingProfile() *Failure {
	return failure("profile_missing", "The saved connection no longer exists. Reload saved connections.")
}

func credentialFailure(err error) *Failure {
	switch {
	case errors.Is(err, credentials.ErrMissing):
		return failure("credential_missing", "The saved password is missing. Enter it again or connect with a temporary password.")
	case errors.Is(err, credentials.ErrCancelled):
		return failure("cancelled", "The password request was cancelled.")
	default:
		return failure("credential_unavailable", "Could not access the system password store. Unlock it or enter a temporary password.")
	}
}

func (s *ProfileStore) lock() (func(), *Failure) {
	if s.path == "" || os.MkdirAll(filepath.Dir(s.path), 0700) != nil {
		return nil, failure("profiles", "Could not open Querylight’s connection settings.")
	}
	lock := flock.New(s.path + ".lock")
	locked, err := lock.TryLock()
	if err != nil || !locked {
		_ = lock.Close()
		return nil, failure("profiles_busy", "Connection settings are in use. Try again in a moment.")
	}
	return func() { _ = lock.Unlock() }, nil
}

func (s *ProfileStore) read() (profileInventory, *Failure) {
	inventory := profileInventory{Version: profileVersion, Profiles: []SavedProfile{}}
	if s.path == "" {
		return inventory, failure("profiles", "Could not open Querylight’s connection settings.")
	}
	if err := readJSON(s.path, maxProfileStore, &inventory); errors.Is(err, os.ErrNotExist) {
		return inventory, nil
	} else if err != nil || inventory.Version != profileVersion || len(inventory.Profiles) > maxProfiles {
		return profileInventory{}, failure("profiles", "Could not read Querylight’s connection settings.")
	}
	seen := make(map[string]bool, len(inventory.Profiles))
	for _, saved := range inventory.Profiles {
		parsed, err := uuid.Parse(saved.ID)
		_, valid := normalizedProfile(saved.Connection)
		if err != nil || parsed.String() != saved.ID || !valid || seen[saved.ID] {
			return profileInventory{}, failure("profiles", "Querylight’s connection settings contain an invalid profile.")
		}
		seen[saved.ID] = true
	}
	return inventory, nil
}

func (s *ProfileStore) write(inventory profileInventory) *Failure {
	if err := writeJSON(s.path, inventory); err != nil {
		return failure("profiles", "Could not save Querylight’s connection settings.")
	}
	return nil
}

func readJSON(path string, maxBytes int64, target any) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return err
	}
	if !stat.Mode().IsRegular() || stat.Size() > maxBytes {
		return errors.New("invalid file type or size")
	}
	limited := &io.LimitedReader{R: file, N: maxBytes + 1}
	decoder := json.NewDecoder(limited)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF || limited.N == 0 {
		return errors.New("invalid extra data")
	}
	return nil
}

func writeJSON(path string, value any) error {
	file, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := encodeJSON(file, value); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func writeExport(path string, value profileFile) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if err := encodeJSON(file, value); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

func encodeJSON(file *os.File, value any) error {
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	err := encoder.Encode(value)
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}
