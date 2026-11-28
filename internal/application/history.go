package application

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/gofrs/flock"
	"github.com/google/uuid"
)

const historyVersion = 1
const maxHistoryEntries = 200
const maxHistoryBytes = 2 * 1024 * 1024
const maxHistoryFile = 16 * 1024 * 1024
const maxHistoryPreferences = 256
const historyRetention = 30 * 24 * time.Hour

type HistoryEntry struct {
	ID         string `json:"id"`
	Schema     string `json:"schema"`
	Mode       string `json:"mode"`
	SQL        string `json:"sql"`
	RecordedAt string `json:"recordedAt"`
}

type HistoryReply struct {
	Enabled bool           `json:"enabled"`
	Notice  bool           `json:"notice"`
	Entries []HistoryEntry `json:"entries"`
	Error   *Failure       `json:"error"`
}

type historyRecord struct {
	Connection string       `json:"connection"`
	Entry      HistoryEntry `json:"entry"`
}

type historyPreference struct {
	Disabled bool `json:"disabled"`
	Informed bool `json:"informed"`
}

type historyFile struct {
	Version     int                          `json:"version"`
	Preferences map[string]historyPreference `json:"preferences"`
	Records     []historyRecord              `json:"records"`
}

type historyStore struct{ path string }

func connectionHistoryKey(cfg ConnectionConfig) string {
	identity := fmt.Sprintf("%q:%d:%q:%t", cfg.Host, cfg.Port, cfg.User, cfg.TLS)
	if cfg.Engine == enginePostgres {
		identity += fmt.Sprintf(":%q:%q", cfg.Engine, cfg.Database)
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(identity)))
}

func NewDesktopService(ctx context.Context) *Service {
	s := NewService(ctx)
	if root, err := os.UserConfigDir(); err == nil {
		s.history = &historyStore{path: filepath.Join(root, "Querylight", "query-history.json")}
		s.savedQueries = &savedQueryStore{path: filepath.Join(root, "Querylight", "saved-queries.json")}
	}
	return s
}

func (s *Service) ListHistory(id string) HistoryReply {
	return s.withHistory(id, func(file *historyFile, key string) (bool, *Failure) { return false, nil })
}

func (s *Service) SetHistoryEnabled(id string, enabled bool) HistoryReply {
	return s.withHistory(id, func(file *historyFile, key string) (bool, *Failure) {
		return true, file.setPreference(key, historyPreference{Disabled: !enabled, Informed: true})
	})
}

func (s *Service) ClearHistory(id string) HistoryReply {
	return s.withHistory(id, func(file *historyFile, key string) (bool, *Failure) {
		file.Records = slices.DeleteFunc(file.Records, func(record historyRecord) bool { return record.Connection == key })
		return true, nil
	})
}

func (s *Service) withHistory(id string, change func(*historyFile, string) (bool, *Failure)) HistoryReply {
	c, fail := s.connection(id)
	if fail != nil {
		return HistoryReply{Error: fail}
	}
	if s.history == nil {
		return HistoryReply{Error: failure("history_access", "Query history storage is unavailable.")}
	}
	return s.history.access(c.historyKey, change)
}

func (s *historyStore) record(key, schema string, req ExecutionRequest) *Failure {
	if !utf8.ValidString(req.SQL) {
		return failure("history_write", "Query submitted. History could not store invalid UTF-8 text.")
	}
	reply := s.access(key, func(file *historyFile, key string) (bool, *Failure) {
		preference := file.Preferences[key]
		if preference.Disabled {
			return false, nil
		}
		if fail := file.setPreference(key, historyPreference{Informed: true}); fail != nil {
			return false, fail
		}
		entry := HistoryEntry{ID: uuid.NewString(), Schema: schema, Mode: req.Mode, SQL: req.SQL, RecordedAt: time.Now().UTC().Format(time.RFC3339Nano)}
		file.Records = append(file.Records, historyRecord{Connection: key, Entry: entry})
		file.prune(time.Now())
		return true, nil
	})
	return reply.Error
}

func (s *historyStore) access(key string, change func(*historyFile, string) (bool, *Failure)) HistoryReply {
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return HistoryReply{Error: failure("history_access", "Could not open Querylight’s query history.")}
	}
	lock := flock.New(s.path + ".lock")
	defer lock.Close()
	locked, err := lock.TryLock()
	if err != nil || !locked {
		return HistoryReply{Error: failure("history_busy", "Query history is busy. Try again in a moment.")}
	}
	file := historyFile{Version: historyVersion, Preferences: map[string]historyPreference{}}
	err = readJSON(s.path, maxHistoryFile, &file)
	if !errors.Is(err, os.ErrNotExist) && (err != nil || !file.valid()) {
		return HistoryReply{Error: failure("history_read", "Could not read Querylight’s query history.")}
	}
	pruned := file.prune(time.Now())
	changed, fail := change(&file, key)
	if fail != nil {
		return HistoryReply{Error: fail}
	}
	if (changed || pruned) && writeJSON(s.path, file) != nil {
		return HistoryReply{Error: failure("history_write", "Could not save Querylight’s query history.")}
	}
	preference := file.Preferences[key]
	reply := HistoryReply{Enabled: !preference.Disabled, Notice: !preference.Informed, Entries: []HistoryEntry{}}
	for i := len(file.Records) - 1; i >= 0; i-- {
		if file.Records[i].Connection == key {
			reply.Entries = append(reply.Entries, file.Records[i].Entry)
		}
	}
	return reply
}

func (f *historyFile) setPreference(key string, preference historyPreference) *Failure {
	if _, ok := f.Preferences[key]; !ok && len(f.Preferences) >= maxHistoryPreferences {
		return failure("history_limit", "Query history settings are full. No history was saved for this connection.")
	}
	f.Preferences[key] = preference
	return nil
}

func (f *historyFile) valid() bool {
	if f.Version != historyVersion || f.Preferences == nil || len(f.Preferences) > maxHistoryPreferences || len(f.Records) > maxHistoryEntries {
		return false
	}
	total := 0
	for _, record := range f.Records {
		entry := record.Entry
		if _, ok := f.Preferences[record.Connection]; !ok || !validRecoveryID(entry.ID) ||
			len(entry.Schema) > 256 || len(entry.SQL) > MaxSQLBytes ||
			(entry.Mode != "rows" && entry.Mode != "statement") {
			return false
		}
		total += len(entry.SQL)
	}
	return total <= maxHistoryBytes
}

func (f *historyFile) prune(now time.Time) bool {
	before := len(f.Records)
	f.Records = slices.DeleteFunc(f.Records, func(record historyRecord) bool {
		recorded, err := time.Parse(time.RFC3339Nano, record.Entry.RecordedAt)
		return err != nil || recorded.Before(now.Add(-historyRetention))
	})
	kept, size := 0, 0
	for i := len(f.Records) - 1; i >= 0; i-- {
		size += len(f.Records[i].Entry.SQL)
		if size > maxHistoryBytes || kept == maxHistoryEntries {
			break
		}
		kept++
	}
	f.Records = slices.Delete(f.Records, 0, len(f.Records)-kept)
	return len(f.Records) != before
}
