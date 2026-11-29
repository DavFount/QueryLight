package application

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSavedQueryLifecycleAndScope(t *testing.T) {
	storage := &savedQueryStore{path: filepath.Join(t.TempDir(), "saved-queries.json")}
	cfg := ConnectionConfig{Engine: enginePostgres, Host: "localhost", Port: 15432, Database: "ops", User: "test", TLS: true}
	scope := connectionHistoryKey(cfg)
	cfg.Database = "other"
	other := connectionHistoryKey(cfg)
	s := NewService(t.Context())
	s.savedQueries = storage
	s.connections["initial"] = &connection{historyKey: scope}
	s.connections["other"] = &connection{historyKey: other}
	s.editors["editor"] = &editor{connectionID: "initial", schema: "migrations"}
	const sql = "  SELECT version\nFROM migrations ORDER BY version DESC LIMIT 1;\n"
	req := SaveQueryRequest{EditorID: "editor", Name: "  Latest migration  ", Mode: "rows", SQL: sql}
	saved := s.SaveQuery(req)
	if saved.Error != nil || len(saved.Queries) != 1 {
		t.Fatalf("save query: %+v", saved.Error)
	}
	query := saved.Queries[0]
	if query.Name != "Latest migration" || query.Schema != "migrations" || query.Mode != "rows" || query.SQL != sql {
		t.Fatal("query text or context changed")
	}
	req.Name = "LATEST MIGRATION"
	if duplicate := s.SaveQuery(req); duplicate.Error == nil || duplicate.Error.Code != "duplicate_query" {
		t.Fatal("a case-insensitive duplicate should be rejected")
	}
	if otherList := s.ListSavedQueries("other"); otherList.Error != nil || len(otherList.Queries) != 0 {
		t.Fatal("saved query appeared under another database")
	}
	if denied := s.DeleteSavedQuery("other", query.ID); denied.Error == nil {
		t.Fatal("deletion crossed database scopes")
	}

	reopened := NewService(t.Context())
	reopened.savedQueries = &savedQueryStore{path: storage.path}
	reopened.connections["reconnected"] = &connection{historyKey: scope}
	list := reopened.ListSavedQueries("reconnected")
	if list.Error != nil || len(list.Queries) != 1 || list.Queries[0] != query {
		t.Fatal("saved query did not survive reopening and reconnecting")
	}
	renamed := reopened.RenameSavedQuery("reconnected", query.ID, "Check dashboard migration")
	query.Name = "Check dashboard migration"
	if renamed.Error != nil || len(renamed.Queries) != 1 || renamed.Queries[0] != query {
		t.Fatal("rename changed the query or did not persist")
	}
	const nextSQL = "SELECT version FROM migration_log;"
	if denied := s.UpdateSavedQuerySQL("other", query.ID, query.SQL, nextSQL); denied.Error == nil {
		t.Fatal("SQL update crossed database scopes")
	}
	updated := reopened.UpdateSavedQuerySQL("reconnected", query.ID, query.SQL, nextSQL)
	query.SQL = nextSQL
	if updated.Error != nil || len(updated.Queries) != 1 || updated.Queries[0] != query {
		t.Fatal("SQL update did not preserve query context")
	}
	if stale := reopened.UpdateSavedQuerySQL("reconnected", query.ID, sql, "SELECT 1"); stale.Error == nil || stale.Error.Code != "saved_query_changed" {
		t.Fatal("stale SQL overwritten")
	}
	if removed := reopened.DeleteSavedQuery("reconnected", query.ID); removed.Error != nil || len(removed.Queries) != 0 {
		t.Fatal("delete did not remove the query")
	}
	if list := reopened.ListSavedQueries("reconnected"); list.Error != nil || len(list.Queries) != 0 {
		t.Fatal("deleted query remained on disk")
	}
}

func TestSavedQueryValidation(t *testing.T) {
	s := NewService(t.Context())
	s.savedQueries = &savedQueryStore{path: filepath.Join(t.TempDir(), "saved-queries.json")}
	s.connections["connection"] = &connection{historyKey: "scope"}
	s.editors["editor"] = &editor{connectionID: "connection"}
	cases := []SaveQueryRequest{
		{EditorID: "editor", Name: "", SQL: "SELECT 1", Mode: "rows"},
		{EditorID: "editor", Name: "line\nbreak", SQL: "SELECT 1", Mode: "rows"},
		{EditorID: "editor", Name: "Blank SQL", SQL: "   ", Mode: "rows"},
		{EditorID: "editor", Name: "Invalid mode", SQL: "SELECT 1", Mode: "other"},
		{EditorID: "editor", Name: "Oversized SQL", SQL: strings.Repeat("x", MaxSQLBytes+1), Mode: "rows"},
	}
	for _, req := range cases {
		if result := s.SaveQuery(req); result.Error == nil || result.Error.Code != "validation" {
			t.Fatalf("accepted invalid saved query %q", req.Name)
		}
	}
	if list := s.ListSavedQueries("connection"); list.Error != nil || len(list.Queries) != 0 {
		t.Fatal("validation failures wrote any saved queries")
	}
}
