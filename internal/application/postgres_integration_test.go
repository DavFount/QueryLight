//go:build integration

package application

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLivePostgreSQLWorkflow(t *testing.T) {
	port := 15432
	if input := os.Getenv("QUERYLIGHT_POSTGRES_PORT"); input != "" {
		var err error
		port, err = strconv.Atoi(input)
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg := ConnectionConfig{
		Engine: enginePostgres, Host: "127.0.0.1", Port: port, User: "querylight",
		Password: "querylight-local-only", Database: "querylight_test",
	}
	if _, err := postgresConnector(cfg); err != nil {
		t.Fatal(err)
	}
	s := NewService(t.Context())
	defer s.Shutdown()
	bad := cfg
	bad.Password = "incorrect-local-test-password"
	if r := s.Connect(bad, true); r.Error == nil || r.Error.Code != "authentication" {
		t.Fatalf("bad authentication: %+v", r.Error)
	}
	tlsConfig := cfg
	tlsConfig.TLS = true
	if r := s.Connect(tlsConfig, true); r.Error == nil {
		t.Fatal("verified TLS unexpectedly downgraded to the plaintext fixture")
	}

	store := &ProfileStore{path: filepath.Join(t.TempDir(), "connections.json"), vault: &testVault{items: map[string]string{}}}
	p := ConnectionProfile{Engine: cfg.Engine, Host: cfg.Host, Port: cfg.Port, User: cfg.User, Database: cfg.Database}
	profile := store.Save(SaveProfileRequest{Connection: p, PasswordMode: "remember", Password: cfg.Password})
	if profile.Error != nil {
		t.Fatal(profile.Error)
	}
	r := store.ConnectSaved(s, profile.Profile.ID, profile.Profile.Connection, false)
	if r.Error != nil || r.Connection.Engine != enginePostgres || r.Connection.Database != cfg.Database {
		t.Fatalf("saved PostgreSQL connection: %+v", r.Error)
	}
	t.Log("server", r.Connection.Version)
	id := r.Connection.ID
	schemas := s.ListSchemas(id)
	if schemas.Error != nil || !slices.Contains(schemas.Schemas, "public") ||
		!slices.Contains(schemas.Schemas, "Odd Schema") || slices.Contains(schemas.Schemas, "private_fixture") {
		t.Fatalf("schema permissions: %+v", schemas)
	}
	tables := s.ListTables(id, "public")
	if tables.Error != nil || !slices.Contains(tables.Tables, TableInfo{Name: "ready_view", Type: "VIEW"}) {
		t.Fatalf("table listing: %+v", tables)
	}
	inspect := func(schema, table string) *QueryResult {
		t.Helper()
		reply := s.StartInspection(id, schema, table)
		if reply.Error != nil {
			t.Fatal(reply.Error)
		}
		defer s.ReleaseOperation(reply.ID)
		op := await(t, s, reply.ID)
		if op.Error != nil {
			t.Fatal(op.Error)
		}
		return op.Result
	}
	odd := inspect("Odd Schema", `odd"table`)
	if odd.Rows[0][1].Value != "First" || odd.Table.EditCandidate {
		t.Fatal("quoted primary-key preview was unordered or editable")
	}
	grid := inspect("public", "grid_rows")
	if len(grid.Rows) != MaxRows || !grid.Truncated || grid.Rows[499][0].Value != "500" {
		t.Fatal("PostgreSQL table preview did not enforce the ordered row cap")
	}
	preview := func(req PostgresPreviewRequest) OperationView {
		t.Helper()
		req.ConnectionID = id
		reply := s.StartPostgresPreview(req)
		if reply.Error != nil {
			t.Fatal(reply.Error)
		}
		defer s.ReleaseOperation(reply.ID)
		return await(t, s, reply.ID)
	}
	filtered := preview(PostgresPreviewRequest{Schema: "public", Table: "grid_rows", Filters: []PostgresPreviewFilter{
		{Column: "label", Op: "contains", Value: "sYNTHETIC row 65"},
		{Column: "id", Op: "equals", Value: "650"},
	}})
	if filtered.Error != nil || len(filtered.Result.Rows) != 1 || filtered.Result.Rows[0][0].Value != "650" || filtered.Result.Truncated {
		t.Fatalf("combined filters did not find the row beyond the preview cap: %+v", filtered.Error)
	}
	sorted := preview(PostgresPreviewRequest{Schema: "public", Table: "grid_rows", SortColumn: "id", SortDirection: "desc"})
	if sorted.Error != nil || len(sorted.Result.Rows) != MaxRows || sorted.Result.Rows[0][0].Value != "650" ||
		sorted.Result.Rows[1][0].Value != "649" || sorted.Result.Rows[MaxRows-1][0].Value != "151" || !sorted.Result.Truncated {
		t.Fatalf("native numeric sort was not applied before the cap: %+v", sorted.Error)
	}
	nulls := preview(PostgresPreviewRequest{Schema: "public", Table: "value_samples", Filters: []PostgresPreviewFilter{
		{Column: "nullable_text", Op: "is_null"}, {Column: "empty_text", Op: "equals", Value: ""},
	}})
	if nulls.Error != nil || len(nulls.Result.Rows) != 1 {
		t.Fatalf("NULL and exact empty string filters did not stay distinct: %+v", nulls.Error)
	}
	noResults := preview(PostgresPreviewRequest{Schema: "public", Table: "grid_rows", Filters: []PostgresPreviewFilter{
		{Column: "label", Op: "contains", Value: "%_"},
	}})
	if noResults.Error != nil || len(noResults.Result.Rows) != 0 || len(noResults.Result.Columns) == 0 {
		t.Fatalf("contains used wildcards or lost empty-result columns: %+v", noResults.Error)
	}
	missing := preview(PostgresPreviewRequest{Schema: "public", Table: "grid_rows", SortColumn: "missing", SortDirection: "asc"})
	if missing.Error == nil || missing.Error.Code != "preview_column" {
		t.Fatalf("unknown sort column was not rejected: %+v", missing.Error)
	}
	quoted := preview(PostgresPreviewRequest{Schema: "Odd Schema", Table: `odd"table`, Filters: []PostgresPreviewFilter{
		{Column: "label", Op: "equals", Value: "Second"},
	}})
	if quoted.Error != nil || len(quoted.Result.Rows) != 1 || quoted.Result.Rows[0][0].Value != "2" {
		t.Fatalf("filtered preview of quoted relation failed: %+v", quoted.Error)
	}

	sample := inspect("public", "value_samples").Rows[0]
	for col, want := range map[int][2]string{
		1: {"null", ""}, 2: {"text", ""}, 3: {"integer", "9223372036854775807"},
		4: {"decimal", "1234567890123456789012.12340000"}, 5: {"temporal", "2026-10-15 12:34:56.123456"},
		6: {"temporal", "2026-10-15 10:34:56.123456+00"}, 7: {"json", `{"as_text": "9223372036854775807", "unicode": "雪"}`},
		8: {"json", `{"count": 1, "string": "hello"}`}, 9: {"binary", "AAH//kFC"},
		10: {"text", "10000000-0000-4000-8000-000000000001"}, 11: {"text", "{1,2,NULL}"}, 12: {"text", "t"},
	} {
		if sample[col].Kind != want[0] || sample[col].Value != want[1] || sample[col].Unavailable {
			t.Fatalf("column %d: %+v, want %q", col, sample[col], want)
		}
	}
	large := inspect("public", "large_cells").Rows[0][1]
	if !large.Unavailable || large.ByteLength != 300000 || large.Value != "" {
		t.Fatal("oversized PostgreSQL text was not marked")
	}
	if rows := inspect("public", "empty_table").Rows; len(rows) != 0 {
		t.Fatal("empty table returned rows")
	}

	e := s.OpenEditor(id, "Odd Schema")
	second := s.OpenEditor(id, "public")
	if e.Error != nil || second.Error != nil {
		t.Fatalf("editor setup: %+v / %+v", e.Error, second.Error)
	}
	s.savedQueries = &savedQueryStore{path: filepath.Join(t.TempDir(), "saved-queries.json")}
	named := s.SaveQuery(SaveQueryRequest{
		EditorID: e.ID, Name: "Check fixture migration", Mode: "rows", SQL: `SELECT label FROM "odd""table" ORDER BY id LIMIT 1;`,
	})
	if named.Error != nil || len(named.Queries) != 1 || named.Queries[0].Schema != "Odd Schema" {
		t.Fatal("saved query did not capture its PostgreSQL editor schema")
	}
	run := func(editor, sql, mode string) OperationView {
		t.Helper()
		reply := s.StartExecution(ExecutionRequest{EditorID: editor, SQL: sql, Mode: mode})
		if reply.Error != nil {
			t.Fatal(reply.Error)
		}
		defer s.ReleaseOperation(reply.ID)
		return await(t, s, reply.ID)
	}
	success := func(editor, sql, mode string) *QueryResult {
		t.Helper()
		op := run(editor, sql, mode)
		if op.Error != nil {
			t.Fatal(op.Error)
		}
		return op.Result
	}
	row := success(e.ID, `SELECT label AS duplicate, 1 AS duplicate FROM "odd""table" ORDER BY id`, "rows")
	if row.Columns[0].Name != row.Columns[1].Name || row.Rows[0][0].Value != "First" {
		t.Fatal("schema context or duplicate headers were lost")
	}
	success(e.ID, "CREATE TEMP TABLE recovery_test (id integer)", "statement")
	if inserted := success(e.ID, "INSERT INTO recovery_test VALUES (1), (2)", "statement"); inserted.AffectedRows != "2" {
		t.Fatal("statement count incorrect")
	}
	if isolated := run(second.ID, "SELECT * FROM recovery_test", "rows"); isolated.Error == nil ||
		isolated.Error.Code != "table" || isolated.Error.SessionLost {
		t.Fatalf("temporary table leaked or SQL error closed the editor: %+v", isolated.Error)
	}
	for _, mode := range []string{"rows", "statement"} {
		op := run(second.ID, "SELECT 1; SELECT 2", mode)
		if op.Error == nil || op.Error.Code != "sql" || op.Error.SessionLost {
			t.Fatalf("multiple statements were accepted or closed the session (%s): %+v", mode, op.Error)
		}
	}
	success(e.ID, "SET bytea_output TO escape", "statement")
	if escaped := success(e.ID, "SELECT bytes FROM public.value_samples", "rows"); escaped.Rows[0][0].Value != "AAH//kFC" {
		t.Fatal("escape-format bytea changed bytes")
	}
	bounded := success(second.ID, "SELECT repeat('x', 250000) FROM generate_series(1, 35)", "rows")
	encoded, err := json.Marshal(bounded)
	if err != nil || !bounded.Truncated || len(bounded.Rows) == 0 || len(encoded) > MaxResultBytes {
		t.Fatal("PostgreSQL result exceeded its serialization budget")
	}
	slow := s.StartExecution(ExecutionRequest{EditorID: second.ID, SQL: "SELECT pg_sleep(15)", Mode: "rows"})
	if slow.Error != nil {
		t.Fatal(slow.Error)
	}
	time.Sleep(100 * time.Millisecond)
	s.CancelOperation(slow.ID)
	cancelled := await(t, s, slow.ID)
	s.ReleaseOperation(slow.ID)
	if cancelled.Status != "cancelled" || cancelled.Error == nil || !cancelled.Error.SessionLost ||
		!cancelled.Error.OutcomeUnknown || !strings.Contains(cancelled.Error.Message, "write may have executed") {
		t.Fatalf("unexpected cancellation feedback: %+v", cancelled)
	}
	success(e.ID, "SELECT COUNT(*) FROM recovery_test", "rows")
	if result := s.Disconnect(id); result.Error != nil {
		t.Fatal(result.Error)
	}
	if result := s.ListSchemas(id); result.Error == nil || result.Error.Code != "disconnected" {
		t.Fatal("closed PostgreSQL connection was still available")
	}
}
