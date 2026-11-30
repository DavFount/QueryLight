//go:build integration

package application

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestLiveAccessRoles(t *testing.T) {
	for _, f := range []struct {
		name, engine, schema, user string
		port                       int
	}{
		{"PostgreSQL", enginePostgres, "editing_fixture", "postgres", 15432},
		{"MariaDB", engineMySQL, "querylight_test", "root", 13306},
		{"MySQL", engineMySQL, "querylight_test", "root", 13307},
	} {
		t.Run(f.name, func(t *testing.T) {
			ctx := context.Background()
			s := NewService(ctx)
			cfg := ConnectionConfig{Engine: f.engine, Host: "127.0.0.1", Port: f.port, Database: "querylight_test", User: f.user, Password: "querylight-root-local-only"}
			connected := s.Connect(cfg, false)
			if connected.Error != nil {
				s.Shutdown()
				t.Fatal(connected.Error)
			}
			id := connected.Connection.ID
			db := s.connections[id].db
			t.Logf("server %s", connected.Connection.Version)
			suffix := strings.ReplaceAll(uuid.NewString()[:12], "-", "")
			login, group, table := "qa_login_"+suffix, "qa_group_"+suffix, "qa_access_"+suffix
			host := "%"
			maria := f.name == "MariaDB"
			account := func(name string, isGroup bool) string {
				if f.engine == enginePostgres || maria && isGroup {
					return quoteTableIdentifier(f.engine, name)
				}
				return "'" + name + "'@'%'"
			}
			exec := func(sql string) {
				t.Helper()
				if _, err := db.ExecContext(ctx, sql); err != nil {
					t.Fatal(err)
				}
			}
			madeLogin, madeGroup, madeTable := false, false, false
			defer func() {
				if madeTable {
					if _, err := db.ExecContext(ctx, "DROP TABLE "+qualifiedTableName(f.engine, f.schema, table)); err != nil {
						t.Error(err)
					}
				}
				for _, p := range []struct {
					name        string
					group, made bool
				}{{login, false, madeLogin}, {group, true, madeGroup}} {
					if !p.made {
						continue
					}
					if f.engine == enginePostgres {
						if _, err := db.ExecContext(ctx, "DROP OWNED BY "+account(p.name, p.group)); err != nil {
							t.Error(err)
						}
					}
					verb := "DROP USER "
					if f.engine == enginePostgres || p.group {
						verb = "DROP ROLE "
					}
					if _, err := db.ExecContext(ctx, verb+account(p.name, p.group)); err != nil {
						t.Error(err)
					}
				}
				s.Shutdown()
			}()
			op := func(req AccessRequest) OperationView {
				t.Helper()
				reply := s.StartAccess(req)
				if reply.Error != nil {
					t.Fatal(reply.Error)
				}
				defer s.ReleaseOperation(reply.ID)
				return await(t, s, reply.ID)
			}
			apply := func(req AccessRequest) {
				t.Helper()
				preview := s.PreviewAccess(req)
				if preview.Error != nil {
					t.Fatal(preview.Error)
				}
				if result := op(req); result.Error != nil {
					t.Fatal(result.Error)
				}
			}
			req := AccessRequest{ConnectionID: id, Role: login, Host: host, Action: "create", Password: "Local-role-test-2026"}
			apply(req)
			madeLogin = true
			groupReq := AccessRequest{ConnectionID: id, Role: group, Host: host, RoleKind: "group", Action: "create_role"}
			apply(groupReq)
			madeGroup = true
			found := s.FindAccessPrincipals(id, suffix)
			if found.Error != nil || len(found.Principals) != 2 {
				t.Fatalf("directory %+v", found)
			}
			exec("CREATE TABLE " + qualifiedTableName(f.engine, f.schema, table) + " (id integer PRIMARY KEY)")
			madeTable = true
			exec("INSERT INTO " + qualifiedTableName(f.engine, f.schema, table) + " VALUES (1)")
			if f.engine == enginePostgres {
				exec("ALTER TABLE " + qualifiedTableName(f.engine, f.schema, table) + " OWNER TO " + account(group, true))
			}
			groupReq.Action, groupReq.Scope, groupReq.Schema, groupReq.Object, groupReq.Privileges = "grant", "table", f.schema, table, []string{"SELECT"}
			apply(groupReq)
			if check := s.CheckAccess(groupReq); check.Error != nil || !check.Allowed {
				t.Fatalf("group privileges %+v", check)
			}
			if f.engine == enginePostgres {
				schemaReq := groupReq
				schemaReq.Scope, schemaReq.Object, schemaReq.Privileges = "schema", "", []string{"USAGE", "CREATE"}
				apply(schemaReq)
			}
			req.Action, req.Scope, req.Schema, req.Object, req.Privileges = "grant", "table", f.schema, table, []string{"SELECT"}
			if check := s.CheckAccess(req); check.Error != nil || check.Allowed {
				t.Fatalf("unexpected direct access %+v", check)
			}
			req.Action, req.GrantedRole, req.GrantedHost = "grant_role", group, host
			apply(req)
			memberships := s.GetAccessMemberships(req)
			if memberships.Error != nil || len(memberships.Memberships) != 1 || memberships.Memberships[0].Name != group || memberships.Memberships[0].Admin {
				t.Fatalf("membership %+v", memberships)
			}
			if f.engine == enginePostgres {
				check := s.CheckAccess(req)
				if check.Error != nil || !check.Allowed || check.Owner != group || !check.OwnerAccess {
					t.Fatalf("inherited ownership %+v", check)
				}
				structure := s.GetTableStructure(id, f.schema, table)
				if structure.Error != nil || structure.Owner != group {
					t.Fatalf("structure owner %+v", structure)
				}
				// Membership alone is not proof of currently inherited ownership.
				exec("GRANT " + account(group, true) + " TO " + account(login, false) + " WITH INHERIT FALSE")
				check = s.CheckAccess(req)
				memberships = s.GetAccessMemberships(req)
				if check.Error != nil || check.Allowed || check.OwnerAccess || memberships.Error != nil || len(memberships.Memberships) != 1 || memberships.Memberships[0].Inherit || !memberships.Memberships[0].SetRole {
					t.Fatalf("non-inherited ownership: check=%+v memberships=%+v", check, memberships)
				}
				exec("GRANT " + account(group, true) + " TO " + account(login, false) + " WITH INHERIT TRUE")
			} else {
				req.Action = "default_role"
				apply(req)
				memberships = s.GetAccessMemberships(req)
				if memberships.Error != nil || len(memberships.Memberships) != 1 || !memberships.Memberships[0].Default {
					t.Fatalf("default membership %+v", memberships)
				}
			}
			userCfg := cfg
			userCfg.User, userCfg.Password = login, "Local-role-test-2026"
			user := s.Connect(userCfg, false)
			if user.Error != nil {
				t.Fatal(user.Error)
			}
			var count int
			if err := s.connections[user.Connection.ID].db.QueryRowContext(ctx, "SELECT count(*) FROM "+qualifiedTableName(f.engine, f.schema, table)).Scan(&count); err != nil || count != 1 {
				t.Fatalf("role-based login access count=%d err=%v", count, err)
			}
			denied := req
			denied.ConnectionID, denied.Action, denied.Role, denied.GrantedRole = user.Connection.ID, "grant_role", f.user, group
			if result := op(denied); result.Error == nil || result.Error.OutcomeUnknown {
				t.Fatalf("unprivileged membership must fail: %+v", result.Error)
			}
			s.Disconnect(user.Connection.ID)
			if f.engine != enginePostgres {
				req.Action = "clear_default_role"
				apply(req)
				memberships = s.GetAccessMemberships(req)
				if memberships.Error != nil || memberships.Memberships[0].Default {
					t.Fatalf("default not cleared %+v", memberships)
				}
			}
			req.Action = "revoke_role"
			apply(req)
			memberships = s.GetAccessMemberships(req)
			if memberships.Error != nil || len(memberships.Memberships) != 0 {
				t.Fatalf("membership remains %+v", memberships)
			}
			if f.engine == enginePostgres {
				check := s.CheckAccess(req)
				if check.Error != nil || check.OwnerAccess || check.Allowed {
					t.Fatalf("revocation lost semantics %+v", check)
				}
			}
			// Authenticate without selecting a MySQL database so loss of database
			// access does not mask the independent table privilege check.
			if f.engine != enginePostgres {
				userCfg.Database = ""
			}
			after := s.Connect(userCfg, false)
			if after.Error != nil {
				t.Fatal(after.Error)
			}
			if err := s.connections[after.Connection.ID].db.QueryRowContext(ctx, "SELECT count(*) FROM "+qualifiedTableName(f.engine, f.schema, table)).Scan(&count); err == nil || safeError(err).Code != "permission" {
				t.Fatalf("revoked member can still read, or wrong failure: %v", err)
			}
			s.Disconnect(after.Connection.ID)
		})
	}
}
