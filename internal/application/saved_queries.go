package application

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gofrs/flock"
	"github.com/google/uuid"
)

const savedQueriesVersion = 1
const maxSavedQueries = 128
const maxSavedQueryBytes = 2 * 1024 * 1024
const maxSavedQueriesFile = 16 * 1024 * 1024
const maxSavedQueryName = 100

type SavedQuery struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Schema string `json:"schema"`
	Mode   string `json:"mode"`
	SQL    string `json:"sql"`
}

type SaveQueryRequest struct {
	EditorID string `json:"editorID"`
	Name     string `json:"name"`
	Mode     string `json:"mode"`
	SQL      string `json:"sql"`
}

type SavedQueriesReply struct {
	Queries []SavedQuery `json:"queries"`
	Error   *Failure     `json:"error"`
}

type savedQueryRecord struct {
	Connection string     `json:"connection"`
	Query      SavedQuery `json:"query"`
}

type savedQueriesFile struct {
	Version int                `json:"version"`
	Records []savedQueryRecord `json:"records"`
}

type savedQueryStore struct{ path string }

func (s *Service) ListSavedQueries(connectionID string) SavedQueriesReply {
	return s.withSavedQueries(connectionID, nil)
}

func (s *Service) SaveQuery(req SaveQueryRequest) SavedQueriesReply {
	name, fail := savedQueryName(req.Name)
	if fail != nil {
		return SavedQueriesReply{Error: fail}
	}
	if !validSavedSQL(req.SQL, req.Mode) {
		return SavedQueriesReply{Error: failure("validation", "Enter valid SQL text up to 128 KiB before saving.")}
	}
	s.mu.Lock()
	e := s.editors[req.EditorID]
	s.mu.Unlock()
	if e == nil {
		return SavedQueriesReply{Error: failure("editor_missing", "This SQL tab is no longer open.")}
	}
	query := SavedQuery{ID: uuid.NewString(), Name: name, Schema: e.schema, Mode: req.Mode, SQL: req.SQL}
	return s.withSavedQueries(e.connectionID, func(records *[]savedQueryRecord, scope string) *Failure {
		if sameSavedName(*records, scope, "", name) {
			return failure("duplicate_query", "A saved query with that name already exists for this connection.")
		}
		*records = append(*records, savedQueryRecord{Connection: scope, Query: query})
		return nil
	})
}

func (s *Service) RenameSavedQuery(connectionID, id, name string) SavedQueriesReply {
	name, fail := savedQueryName(name)
	if fail != nil {
		return SavedQueriesReply{Error: fail}
	}
	return s.withSavedQueries(connectionID, func(records *[]savedQueryRecord, scope string) *Failure {
		index := savedQueryIndex(*records, scope, id)
		if index < 0 {
			return failure("saved_query_missing", "This saved query is no longer available for this connection.")
		}
		if sameSavedName(*records, scope, id, name) {
			return failure("duplicate_query", "A saved query with that name already exists for this connection.")
		}
		(*records)[index].Query.Name = name
		return nil
	})
}

func (s *Service) DeleteSavedQuery(connectionID, id string) SavedQueriesReply {
	return s.withSavedQueries(connectionID, func(records *[]savedQueryRecord, scope string) *Failure {
		index := savedQueryIndex(*records, scope, id)
		if index < 0 {
			return failure("saved_query_missing", "This saved query is no longer available for this connection.")
		}
		*records = slices.Delete(*records, index, index+1)
		return nil
	})
}

func (s *Service) withSavedQueries(connectionID string, change func(*[]savedQueryRecord, string) *Failure) SavedQueriesReply {
	c, fail := s.connection(connectionID)
	if fail != nil {
		return SavedQueriesReply{Error: fail}
	}
	if s.savedQueries == nil {
		return SavedQueriesReply{Error: failure("saved_queries_access", "Saved query storage is unavailable.")}
	}
	return s.savedQueries.access(c.historyKey, change)
}

func (s *savedQueryStore) access(scope string, change func(*[]savedQueryRecord, string) *Failure) SavedQueriesReply {
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return SavedQueriesReply{Error: failure("saved_queries_access", "Could not open Querylight’s saved queries.")}
	}
	lock := flock.New(s.path + ".lock")
	defer lock.Close()
	locked, err := lock.TryLock()
	if err != nil || !locked {
		return SavedQueriesReply{Error: failure("saved_queries_busy", "Saved queries are busy. Try again in a moment.")}
	}
	file := savedQueriesFile{Version: savedQueriesVersion}
	err = readJSON(s.path, maxSavedQueriesFile, &file)
	if !errors.Is(err, os.ErrNotExist) && (err != nil || file.Version != savedQueriesVersion || !validSavedQueries(file.Records)) {
		return SavedQueriesReply{Error: failure("saved_queries_read", "Could not read Querylight’s saved queries.")}
	}
	if change != nil {
		if fail := change(&file.Records, scope); fail != nil {
			return SavedQueriesReply{Error: fail}
		}
		if !validSavedQueries(file.Records) {
			return SavedQueriesReply{Error: failure("saved_queries_limit", "Saved queries are limited to 128 entries or 2 MiB of SQL.")}
		}
		if err := writeJSON(s.path, file); err != nil {
			return SavedQueriesReply{Error: failure("saved_queries_write", "Could not update Querylight’s saved queries.")}
		}
	}
	result := []SavedQuery{}
	for _, record := range file.Records {
		if record.Connection == scope {
			result = append(result, record.Query)
		}
	}
	slices.SortFunc(result, func(a, b SavedQuery) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return SavedQueriesReply{Queries: result}
}

func validSavedQueries(records []savedQueryRecord) bool {
	if len(records) > maxSavedQueries {
		return false
	}
	total := 0
	seen := make(map[string]bool, len(records))
	for _, record := range records {
		q := record.Query
		name, fail := savedQueryName(q.Name)
		if record.Connection == "" || !validRecoveryID(q.ID) || seen[q.ID] ||
			fail != nil || name != q.Name || !validSavedSQL(q.SQL, q.Mode) ||
			len(q.Schema) > 256 || !utf8.ValidString(q.Schema) {
			return false
		}
		seen[q.ID] = true
		total += len(q.SQL)
	}
	return total <= maxSavedQueryBytes
}

func savedQueryName(name string) (string, *Failure) {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxSavedQueryName ||
		strings.ContainsFunc(name, unicode.IsControl) {
		return "", failure("validation", "Enter a query name up to 100 characters.")
	}
	return name, nil
}

func validSavedSQL(sql, mode string) bool {
	return strings.TrimSpace(sql) != "" && len(sql) <= MaxSQLBytes && utf8.ValidString(sql) &&
		(mode == "rows" || mode == "statement")
}

func savedQueryIndex(records []savedQueryRecord, scope, id string) int {
	return slices.IndexFunc(records, func(record savedQueryRecord) bool {
		return record.Connection == scope && record.Query.ID == id
	})
}

func sameSavedName(records []savedQueryRecord, scope, excludeID, name string) bool {
	return slices.ContainsFunc(records, func(record savedQueryRecord) bool {
		return record.Connection == scope && record.Query.ID != excludeID && strings.EqualFold(record.Query.Name, name)
	})
}

func (s *Service) UpdateSavedQuerySQL(connectionID, id, original, next string) SavedQueriesReply {
	if !validSavedSQL(next, "rows") || len(original) > MaxSQLBytes {
		return SavedQueriesReply{Error: failure("validation", "Enter valid SQL text up to 128 KiB before saving.")}
	}
	return s.withSavedQueries(connectionID, func(records *[]savedQueryRecord, scope string) *Failure {
		index := savedQueryIndex(*records, scope, id)
		if index < 0 {
			return failure("saved_query_missing", "This saved query is no longer available for this connection.")
		}
		query := &(*records)[index].Query
		if query.SQL != original {
			return failure("saved_query_changed", "This saved query changed. Reload the list before editing it.")
		}
		query.SQL = next
		return nil
	})
}
