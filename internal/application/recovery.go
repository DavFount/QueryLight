package application

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gofrs/flock"
	"github.com/google/uuid"
)

const recoveryVersion = 1
const maxRecoveryDrafts = 32
const maxRecoveryBytes = 1024 * 1024
const maxRecoveryFile = 8 * 1024 * 1024

type SQLDraft struct {
	Engine   string `json:"engine,omitempty"`
	Database string `json:"database,omitempty"`
	ID       string `json:"id"`
	Address  string `json:"address"`
	Schema   string `json:"schema"`
	Mode     string `json:"mode"`
	SQL      string `json:"sql"`
}

type RecoveryReply struct {
	Epoch  string     `json:"epoch"`
	Drafts []SQLDraft `json:"drafts"`
	Error  *Failure   `json:"error"`
}

type recoveryFile struct {
	Version int        `json:"version"`
	Epoch   string     `json:"epoch"`
	Drafts  []SQLDraft `json:"drafts"`
}

type RecoveryStore struct{ path string }

func NewRecoveryStore() *RecoveryStore {
	root, err := os.UserConfigDir()
	if err != nil {
		return &RecoveryStore{}
	}
	return &RecoveryStore{path: filepath.Join(root, "Querylight", "sql-recovery.json")}
}

func (s *RecoveryStore) List() RecoveryReply {
	unlock, fail := s.lock()
	if fail != nil {
		return RecoveryReply{Error: fail}
	}
	defer unlock()
	file, fail := s.read()
	return RecoveryReply{Epoch: file.Epoch, Drafts: file.Drafts, Error: fail}
}

func (s *RecoveryStore) SetEnabled(enabled bool) RecoveryReply {
	unlock, fail := s.lock()
	if fail != nil {
		return RecoveryReply{Error: fail}
	}
	defer unlock()
	if !enabled {
		entries, err := os.ReadDir(filepath.Dir(s.path))
		if err != nil {
			return RecoveryReply{Error: failure("recovery_write", "Could not remove saved SQL recovery drafts.")}
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), "."+filepath.Base(s.path)+"-") {
				if err := os.Remove(filepath.Join(filepath.Dir(s.path), entry.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
					return RecoveryReply{Error: failure("recovery_write", "Could not remove saved SQL recovery drafts.")}
				}
			}
		}
		if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return RecoveryReply{Error: failure("recovery_write", "Could not remove saved SQL recovery drafts.")}
		}
		return RecoveryReply{}
	}
	file, fail := s.read()
	if fail != nil {
		return RecoveryReply{Error: fail}
	}
	if file.Epoch == "" {
		file.Epoch = uuid.NewString()
		if fail = s.write(file); fail != nil {
			return RecoveryReply{Error: fail}
		}
	}
	return RecoveryReply{Epoch: file.Epoch, Drafts: file.Drafts}
}

// Checkpoint replaces a tab's previous edit. Empty text discards that copy.
func (s *RecoveryStore) Checkpoint(epoch string, draft SQLDraft) ActionReply {
	if !validDraft(draft) {
		return ActionReply{Error: failure("recovery_limit", "SQL recovery supports up to 128 KiB per tab. Your editor text is still open.")}
	}
	return s.change(epoch, draft.ID, &draft)
}

func (s *RecoveryStore) Delete(epoch, id string) ActionReply {
	return s.change(epoch, id, nil)
}

func (s *RecoveryStore) change(epoch, id string, next *SQLDraft) ActionReply {
	unlock, fail := s.lock()
	if fail != nil {
		return ActionReply{Error: fail}
	}
	defer unlock()
	file, fail := s.read()
	if fail != nil {
		return ActionReply{Error: fail}
	}
	if epoch == "" || epoch != file.Epoch {
		return ActionReply{Error: failure("recovery_changed", "SQL recovery settings changed. Reopen Connections to reload them.")}
	}

	index := slices.IndexFunc(file.Drafts, func(d SQLDraft) bool { return d.ID == id })
	if next == nil || strings.TrimSpace(next.SQL) == "" {
		if index == -1 {
			return ActionReply{}
		}
		file.Drafts = slices.Delete(file.Drafts, index, index+1)
	} else if index == -1 {
		file.Drafts = append(file.Drafts, *next)
	} else {
		file.Drafts[index] = *next
	}
	if !boundedDrafts(file.Drafts) {
		return ActionReply{Error: failure("recovery_limit", "SQL recovery is full (32 tabs or 1 MiB). Remove older recovery drafts to make space.")}
	}
	return ActionReply{Error: s.write(file)}
}

func (s *RecoveryStore) lock() (func(), *Failure) {
	if s.path == "" || os.MkdirAll(filepath.Dir(s.path), 0700) != nil {
		return nil, failure("recovery_access", "Could not open Querylight’s SQL recovery settings.")
	}
	lock := flock.New(s.path + ".lock")
	locked, err := lock.TryLock()
	if err != nil || !locked {
		_ = lock.Close()
		return nil, failure("recovery_busy", "SQL recovery is busy. Try again in a moment.")
	}
	return func() { _ = lock.Close() }, nil
}

func (s *RecoveryStore) read() (recoveryFile, *Failure) {
	file := recoveryFile{Version: recoveryVersion}
	err := readJSON(s.path, maxRecoveryFile, &file)
	if errors.Is(err, os.ErrNotExist) {
		return file, nil
	}
	invalid := failure("recovery_read", "Could not read saved SQL recovery drafts. Turn off recovery to clear its saved data.")
	if err != nil || file.Version != recoveryVersion || !validRecoveryID(file.Epoch) || !boundedDrafts(file.Drafts) {
		return recoveryFile{}, invalid
	}
	seen := make(map[string]bool, len(file.Drafts))
	for _, draft := range file.Drafts {
		if seen[draft.ID] || !validDraft(draft) || strings.TrimSpace(draft.SQL) == "" {
			return recoveryFile{}, invalid
		}
		seen[draft.ID] = true
	}
	return file, nil
}

func (s *RecoveryStore) write(file recoveryFile) *Failure {
	if err := writeJSON(s.path, file); err != nil {
		return failure("recovery_write", "Could not save SQL recovery drafts. Your editor text is still open.")
	}
	return nil
}

func validRecoveryID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed.String() == id
}

func validDraft(d SQLDraft) bool {
	validTarget := d.Engine == "" || d.Engine == engineMySQL ||
		(d.Engine == enginePostgres && d.Database != "" && len(d.Database) <= 256 && utf8.ValidString(d.Database))
	return validTarget && validRecoveryID(d.ID) && d.Address != "" && len(d.Address) <= 300 && utf8.ValidString(d.Address) &&
		len(d.Schema) <= 256 && utf8.ValidString(d.Schema) &&
		(d.Mode == "rows" || d.Mode == "statement") && len(d.SQL) <= MaxSQLBytes && utf8.ValidString(d.SQL)
}

func boundedDrafts(drafts []SQLDraft) bool {
	total := 0
	for _, draft := range drafts {
		total += len(draft.SQL)
	}
	return len(drafts) <= maxRecoveryDrafts && total <= maxRecoveryBytes
}
