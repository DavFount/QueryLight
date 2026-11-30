package application

import (
	"context"
	"database/sql"
	"strings"
	"time"
	"unicode/utf8"
)

type AccessPrincipal struct {
	Name string `json:"name"`
	Host string `json:"host"`
	Kind string `json:"kind"`
}
type AccessPrincipalsReply struct {
	Principals []AccessPrincipal `json:"principals"`
	Truncated  bool              `json:"truncated"`
	Error      *Failure          `json:"error"`
}

// Search only public identity fields: authentication strings never enter a DTO.
// Catalog visibility is server-controlled. Manual entry remains available.
func (s *Service) FindAccessPrincipals(connectionID, search string) AccessPrincipalsReply {
	c, fail := s.connection(connectionID)
	if fail != nil {
		return AccessPrincipalsReply{Error: fail}
	}
	if len(search) > 256 || !utf8.ValidString(search) || strings.ContainsRune(search, 0) {
		return AccessPrincipalsReply{Error: failure("validation", "Search accounts with at most 256 bytes.")}
	}
	ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
	defer cancel()
	statement := `SELECT User,Host,'account' FROM mysql.user WHERE LOCATE(?,User)>0 ORDER BY User,Host LIMIT 101`
	if c.info.Engine == enginePostgres {
		statement = `SELECT rolname,'',CASE WHEN rolcanlogin THEN 'login' ELSE 'group' END FROM pg_catalog.pg_roles WHERE strpos(rolname,$1)>0 ORDER BY rolname LIMIT 101`
	} else if strings.Contains(strings.ToLower(c.info.Version), "mariadb") {
		statement = `SELECT User,Host,CASE WHEN is_role='Y' THEN 'group' ELSE 'login' END FROM mysql.user WHERE LOCATE(?,User)>0 ORDER BY User,Host LIMIT 101`
	}
	rows, err := c.db.QueryContext(ctx, statement, search)
	if err != nil {
		return AccessPrincipalsReply{Error: safeError(err)}
	}
	defer rows.Close()
	reply := AccessPrincipalsReply{Principals: []AccessPrincipal{}}
	for rows.Next() {
		var p AccessPrincipal
		if err := rows.Scan(&p.Name, &p.Host, &p.Kind); err != nil {
			return AccessPrincipalsReply{Error: safeError(err)}
		}
		if len(reply.Principals) == 100 {
			reply.Truncated = true
			break
		}
		reply.Principals = append(reply.Principals, p)
	}
	if err := rows.Err(); err != nil {
		return AccessPrincipalsReply{Error: safeError(err)}
	}
	return reply
}

type AccessMembership struct {
	Name    string `json:"name"`
	Host    string `json:"host"`
	Admin   bool   `json:"admin"`
	Inherit bool   `json:"inherit"`
	SetRole bool   `json:"setRole"`
	Default bool   `json:"default"`
}
type AccessMembershipsReply struct {
	Memberships []AccessMembership `json:"memberships"`
	Truncated   bool               `json:"truncated"`
	Error       *Failure           `json:"error"`
}

func (s *Service) GetAccessMemberships(req AccessRequest) AccessMembershipsReply {
	c, fail := s.connection(req.ConnectionID)
	if fail != nil {
		return AccessMembershipsReply{Error: fail}
	}
	req, fail = accessGrantMode(c, req)
	if fail != nil {
		return AccessMembershipsReply{Error: fail}
	}
	// Validate recipient without requiring a group selection for this read.
	validation := req
	validation.Action, validation.Scope, validation.Schema, validation.Object, validation.Privileges = "grant", "database", "validation", "", []string{"CREATE"}
	if preview := accessSQL(c.info.Engine, validation, true); preview.Error != nil {
		return AccessMembershipsReply{Error: preview.Error}
	}
	ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
	defer cancel()
	existsSQL := `SELECT EXISTS(SELECT 1 FROM mysql.user WHERE BINARY User=BINARY ? AND BINARY Host=BINARY ?)`
	existsArgs := []any{req.Role, req.Host}
	if c.info.Engine == enginePostgres {
		existsSQL = `SELECT EXISTS(SELECT 1 FROM pg_catalog.pg_roles WHERE rolname=$1)`
		existsArgs = []any{req.Role}
	} else if req.mariaDB && req.RoleKind == "group" {
		existsArgs = []any{req.Role, ""}
	}
	var exists bool
	if err := c.db.QueryRowContext(ctx, existsSQL, existsArgs...).Scan(&exists); err != nil {
		return AccessMembershipsReply{Error: safeError(err)}
	}
	if !exists {
		return AccessMembershipsReply{Error: failure("account", "No visible account matches this exact name and host. Check the identity and catalog permissions.")}
	}
	statement := `SELECT e.FROM_USER,e.FROM_HOST,e.WITH_ADMIN_OPTION='Y',false,false,EXISTS(SELECT 1 FROM mysql.default_roles d WHERE d.USER=e.TO_USER AND d.HOST=e.TO_HOST AND d.DEFAULT_ROLE_USER=e.FROM_USER AND d.DEFAULT_ROLE_HOST=e.FROM_HOST) FROM mysql.role_edges e WHERE e.TO_USER=? AND e.TO_HOST=? ORDER BY e.FROM_USER,e.FROM_HOST LIMIT 101`
	args := []any{req.Role, req.Host}
	if c.info.Engine == enginePostgres {
		statement = `SELECT r.rolname,'',m.admin_option,COALESCE((to_jsonb(m)->>'inherit_option')::boolean,u.rolinherit),COALESCE((to_jsonb(m)->>'set_option')::boolean,true),false FROM pg_catalog.pg_auth_members m JOIN pg_catalog.pg_roles r ON r.oid=m.roleid JOIN pg_catalog.pg_roles u ON u.oid=m.member WHERE u.rolname=$1 ORDER BY r.rolname LIMIT 101`
		args = []any{req.Role}
	} else if req.mariaDB {
		statement = `SELECT m.Role,'',m.Admin_option='Y',false,false,COALESCE(u.default_role=m.Role,false) FROM mysql.roles_mapping m LEFT JOIN mysql.user u ON u.User=m.User AND u.Host=m.Host WHERE m.User=? AND m.Host=? ORDER BY m.Role LIMIT 101`
		if req.RoleKind == "group" {
			args = []any{req.Role, ""}
		}
	}
	rows, err := c.db.QueryContext(ctx, statement, args...)
	if err != nil {
		return AccessMembershipsReply{Error: safeError(err)}
	}
	defer rows.Close()
	reply := AccessMembershipsReply{Memberships: []AccessMembership{}}
	for rows.Next() {
		var item AccessMembership
		if err := rows.Scan(&item.Name, &item.Host, &item.Admin, &item.Inherit, &item.SetRole, &item.Default); err != nil {
			return AccessMembershipsReply{Error: safeError(err)}
		}
		if len(reply.Memberships) == 100 {
			reply.Truncated = true
			break
		}
		reply.Memberships = append(reply.Memberships, item)
	}
	if err := rows.Err(); err != nil {
		return AccessMembershipsReply{Error: safeError(err)}
	}
	return reply
}

type accessQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func accessOwner(ctx context.Context, db accessQuerier, req AccessRequest) (string, bool, error) {
	statement := `SELECT pg_catalog.pg_get_userbyid(c.relowner), pg_catalog.pg_has_role($1::text,c.relowner,'USAGE') OR (SELECT rolsuper FROM pg_catalog.pg_roles WHERE rolname=$1) FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname=$2 AND c.relname=$3`
	args := []any{req.Role, req.Schema, req.Object}
	if req.Scope == "database" {
		statement = `SELECT pg_catalog.pg_get_userbyid(datdba),pg_catalog.pg_has_role($1::text,datdba,'USAGE') OR (SELECT rolsuper FROM pg_catalog.pg_roles WHERE rolname=$1) FROM pg_catalog.pg_database WHERE datname=$2`
		args = args[:2]
	} else if req.Scope == "schema" {
		statement = `SELECT pg_catalog.pg_get_userbyid(nspowner),pg_catalog.pg_has_role($1::text,nspowner,'USAGE') OR (SELECT rolsuper FROM pg_catalog.pg_roles WHERE rolname=$1) FROM pg_catalog.pg_namespace WHERE nspname=$2`
		args = args[:2]
	}
	var owner string
	var access bool
	err := db.QueryRowContext(ctx, statement, args...).Scan(&owner, &access)
	return owner, access, err
}
