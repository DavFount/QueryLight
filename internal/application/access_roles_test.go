package application

import (
	"database/sql/driver"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestAccessRoleSQL(t *testing.T) {
	for _, tc := range []struct {
		name, engine, action, kind, role, host, group, groupHost, want string
		maria                                                          bool
	}{
		{name: "postgres group", engine: enginePostgres, action: "create_role", kind: "group", role: `edit"ors`, want: `CREATE ROLE "edit""ors" NOLOGIN`},
		{name: "postgres membership", engine: enginePostgres, action: "grant_role", role: "teammate", group: `edit"ors`, want: `GRANT "edit""ors" TO "teammate"`},
		{name: "postgres remove", engine: enginePostgres, action: "revoke_role", role: "teammate", group: "editors", want: `REVOKE "editors" FROM "teammate"`},
		{name: "mysql group", engine: engineMySQL, action: "create_role", kind: "group", role: "edit'ors", host: "%", want: `CREATE ROLE 'edit''ors'@'%'`},
		{name: "mysql assignment", engine: engineMySQL, action: "grant_role", role: "teammate", host: "localhost", group: "editors", groupHost: "%", want: `GRANT 'editors'@'%' TO 'teammate'@'localhost'`},
		{name: "mysql default", engine: engineMySQL, action: "default_role", role: "teammate", host: "localhost", group: "editors", groupHost: "%", want: `SET DEFAULT ROLE 'editors'@'%' TO 'teammate'@'localhost'`},
		{name: "mysql clear", engine: engineMySQL, action: "clear_default_role", role: "teammate", host: "localhost", want: `SET DEFAULT ROLE NONE TO 'teammate'@'localhost'`},
		{name: "maria group", engine: engineMySQL, maria: true, action: "create_role", kind: "group", role: "edit`ors", want: "CREATE ROLE `edit``ors`"},
		{name: "maria assignment", engine: engineMySQL, maria: true, action: "grant_role", role: "teammate", host: "localhost", group: "editors", want: "GRANT `editors` TO 'teammate'@'localhost'"},
		{name: "maria group member", engine: engineMySQL, maria: true, action: "revoke_role", kind: "group", role: "team", group: "editors", want: "REVOKE `editors` FROM `team`"},
		{name: "maria default", engine: engineMySQL, maria: true, action: "default_role", role: "teammate", host: "localhost", group: "editors", want: "SET DEFAULT ROLE `editors` FOR 'teammate'@'localhost'"},
		{name: "maria clear", engine: engineMySQL, maria: true, action: "clear_default_role", role: "teammate", host: "localhost", want: "SET DEFAULT ROLE NONE FOR 'teammate'@'localhost'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := AccessRequest{mariaDB: tc.maria, Action: tc.action, RoleKind: tc.kind, Role: tc.role, Host: tc.host, GrantedRole: tc.group, GrantedHost: tc.groupHost}
			preview := accessSQL(tc.engine, req, true)
			execute := accessSQL(tc.engine, req, false)
			if preview.Error != nil || execute.Error != nil || preview.SQL != tc.want || execute.SQL != preview.SQL {
				t.Fatalf("preview=%+v execute=%+v want=%s", preview, execute, tc.want)
			}
		})
	}
}

func TestAccessChangesExecuteOnceOutsideEditorTransactions(t *testing.T) {
	for _, tc := range []struct {
		name, engine, code string
		err                error
		unknown            bool
	}{
		{"success", enginePostgres, "", nil, false},
		{"permission", enginePostgres, "permission", &pgconn.PgError{Code: "42501", Severity: "ERROR"}, false},
		{"mysql permission", engineMySQL, "permission", &mysql.MySQLError{Number: 1142}, false},
		{"bad connection", engineMySQL, "access_unknown", driver.ErrBadConn, true},
		{"lost acknowledgement", enginePostgres, "access_unknown", io.ErrUnexpectedEOF, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			script := &databaseCreateScript{err: tc.err}
			s := databaseScriptService(tc.engine, script)
			defer s.Shutdown()
			req := AccessRequest{ConnectionID: "fixture", Action: "grant_role", Role: "member", Host: "localhost", GrantedRole: "editors", GrantedHost: "%"}
			preview := s.PreviewAccess(req)
			if preview.Error != nil || script.calls.Load() != 0 {
				t.Fatal("preview executed or failed")
			}
			start := s.StartAccess(req)
			if start.Error != nil {
				t.Fatal(start.Error)
			}
			result := waitDatabaseOperation(t, s, start.ID)
			if tc.code == "" {
				if result.Error != nil || result.Status != "succeeded" {
					t.Fatal(result.Error)
				}
			} else if result.Error == nil || result.Error.Code != tc.code || result.Error.OutcomeUnknown != tc.unknown {
				t.Fatalf("incorrect failure %+v", result.Error)
			}
			if script.calls.Load() != 1 || script.begins.Load() != 0 || script.statement != preview.SQL {
				t.Fatal("change retried, entered a transaction or differed from review")
			}
		})
	}
}

func TestCancelledAccessChangeRetainsUncertainty(t *testing.T) {
	script := &databaseCreateScript{started: make(chan struct{})}
	s := databaseScriptService(enginePostgres, script)
	defer s.Shutdown()
	start := s.StartAccess(AccessRequest{ConnectionID: "fixture", Action: "grant_role", Role: "member", GrantedRole: "editors"})
	if start.Error != nil {
		t.Fatal(start.Error)
	}
	select {
	case <-script.started:
	case <-time.After(time.Second):
		t.Fatal("change never started")
	}
	s.CancelOperation(start.ID)
	result := waitDatabaseOperation(t, s, start.ID)
	if result.Error == nil || !result.Error.OutcomeUnknown || result.Error.Code != "access_unknown" || script.calls.Load() != 1 {
		t.Fatal("cancelled access change must require inspection")
	}
}

func TestAccessRoleValidation(t *testing.T) {
	for _, req := range []AccessRequest{
		{Action: "create_role", Role: "group"},
		{Action: "grant_role", Role: "member"},
		{Action: "grant_role", Role: "same", GrantedRole: "same"},
		{Action: "default_role", Role: "member", GrantedRole: "group"},
		{Action: "clear_default_role", Role: "member"},
		{Action: "grant_role", Role: "member", GrantedRole: "group\x00injection"},
		{Action: "create", Role: "group", RoleKind: "group", Password: "secret"},
		{Action: "create_role", Role: strings.Repeat("a", 64), RoleKind: "group"},
		{Action: "grant_role", Role: "member", GrantedRole: "group", RoleKind: "other"},
	} {
		if got := accessSQL(enginePostgres, req, false); got.Error == nil {
			t.Fatalf("accepted %+v: %s", req, got.SQL)
		}
	}
	for _, req := range []AccessRequest{
		{Action: "grant_role", Role: "member", Host: "localhost", GrantedRole: "group"},
		{Action: "grant_role", Role: "member", Host: "localhost", GrantedRole: "bad\\name", GrantedHost: "%"},
		{Action: "default_role", Role: "group", RoleKind: "group", Host: "%", GrantedRole: "other", GrantedHost: "%"},
	} {
		if got := accessSQL(engineMySQL, req, false); got.Error == nil {
			t.Fatalf("accepted %+v", req)
		}
	}
	// Hostless MariaDB group identities may receive object grants.
	req := AccessRequest{mariaDB: true, Action: "grant", RoleKind: "group", Role: "team`role", Scope: "table", Schema: "db", Object: "t", Privileges: []string{"SELECT"}}
	got := accessSQL(engineMySQL, req, true)
	if got.Error != nil || !strings.HasSuffix(got.SQL, " TO `team``role`") {
		t.Fatalf("invalid group grant: %+v", got)
	}
}
