package application

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

type AccessRequest struct {
	literalDatabaseGrants bool
	ConnectionID          string   `json:"connectionID"`
	Action                string   `json:"action"`
	Role                  string   `json:"role"`
	Host                  string   `json:"host"`
	Scope                 string   `json:"scope"`
	Schema                string   `json:"schema"`
	Object                string   `json:"object"`
	Privilege             string   `json:"privilege"`
	Privileges            []string `json:"privileges"`
	Password              string   `json:"password"`
}

func accessSQL(engine string, req AccessRequest, review bool) CreatePreview {
	invalid := func(note string) CreatePreview { return CreatePreview{Error: failure("validation", note)} }
	postgres := engine == enginePostgres
	// MySQL account names are string literals. Reject backslash so the same
	// escaping is correct with or without NO_BACKSLASH_ESCAPES.
	literalOK := func(value string, limit int) bool {
		return len(value) <= limit && strings.TrimSpace(value) != "" && utf8.ValidString(value) && !strings.ContainsAny(value, "\x00\\")
	}
	literal := func(value string) string { return "'" + strings.ReplaceAll(value, "'", "''") + "'" }
	if postgres && !validTableNames(engine, req.Role) || !postgres && (!literalOK(req.Role, 128) || !literalOK(req.Host, 255)) {
		return invalid("Enter a valid role or account name and host.")
	}
	account := quoteTableIdentifier(engine, req.Role)
	if !postgres {
		account = literal(req.Role) + "@" + literal(req.Host)
	}
	if req.Action == "create" {
		password := req.Password
		if !review && !literalOK(password, 1024) {
			return invalid("Enter a password without backslashes or NUL characters.")
		}
		if review {
			password = "[password entered]"
		}
		if postgres {
			return CreatePreview{SQL: "CREATE ROLE " + account + " LOGIN PASSWORD " + literal(password)}
		}
		return CreatePreview{SQL: "CREATE USER " + account + " IDENTIFIED BY " + literal(password)}
	}
	if req.Action != "grant" && req.Action != "revoke" {
		return invalid("Choose Grant or Revoke.")
	}
	if !validTableNames(engine, req.Schema) {
		return invalid("Enter the target database or schema.")
	}
	var target, allowed string
	switch req.Scope {
	case "database":
		schema := req.Schema
		if !postgres && !req.literalDatabaseGrants {
			schema = escapeDatabaseGrantPattern(schema)
		}
		target = quoteTableIdentifier(engine, schema) + ".*"
		allowed = "SELECT INSERT UPDATE DELETE CREATE ALTER DROP INDEX REFERENCES"
		if postgres {
			target = "DATABASE " + quoteTableIdentifier(engine, req.Schema)
			allowed = "CONNECT CREATE TEMPORARY"
		}
	case "schema":
		if !postgres {
			return invalid("Choose database scope for this engine.")
		}
		target = "SCHEMA " + quoteTableIdentifier(engine, req.Schema)
		allowed = "USAGE CREATE"
	case "table", "sequence":
		if !validTableNames(engine, req.Object) {
			return invalid("Enter the target table or sequence name.")
		}
		target = qualifiedTableName(engine, req.Schema, req.Object)
		allowed = "SELECT INSERT UPDATE DELETE REFERENCES"
		if req.Scope == "sequence" {
			if !postgres {
				return invalid("Choose a table for this engine.")
			}
			target = "SEQUENCE " + target
			allowed = "USAGE SELECT UPDATE"
		} else if postgres {
			target = "TABLE " + target
		} else {
			allowed += " ALTER DROP INDEX"
		}
	default:
		return invalid("Choose a supported permission scope.")
	}
	privileges := req.selectedPrivileges()
	if len(privileges) == 0 || len(privileges) > len(strings.Fields(allowed)) {
		return invalid("Select at least one privilege for this scope.")
	}
	seen := make(map[string]bool, len(privileges))
	for _, privilege := range privileges {
		if privilege == "" || strings.Contains(privilege, " ") || !strings.Contains(" "+allowed+" ", " "+privilege+" ") || seen[privilege] {
			return invalid("Choose distinct, supported privileges for this scope.")
		}
		seen[privilege] = true
	}

	verb, recipient := "GRANT", " TO "
	if req.Action == "revoke" {
		verb, recipient = "REVOKE", " FROM "
	}
	return CreatePreview{SQL: verb + " " + strings.Join(privileges, ", ") + " ON " + target + recipient + account}
}

func (req AccessRequest) selectedPrivileges() []string {
	if req.Privileges != nil {
		return req.Privileges
	}
	if req.Privilege != "" {
		return []string{req.Privilege}
	}
	return nil
}

func escapeDatabaseGrantPattern(schema string) string {
	return strings.NewReplacer(`\`, `\\`, "_", `\_`, "%", `\%`).Replace(schema)
}

func accessGrantMode(c *connection, req AccessRequest) (AccessRequest, *Failure) {
	if c.info.Engine == enginePostgres || strings.Contains(strings.ToLower(c.info.Version), "mariadb") ||
		req.Action == "create" || !strings.ContainsAny(req.Schema, "_%") {
		return req, nil
	}
	ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
	defer cancel()
	rows, err := c.db.QueryContext(ctx, "SHOW VARIABLES LIKE 'partial_revokes'")
	if err != nil {
		return req, safeError(err)
	}
	defer rows.Close()
	if rows.Next() {
		var name, value string
		if err := rows.Scan(&name, &value); err != nil {
			return req, safeError(err)
		}
		req.literalDatabaseGrants = strings.EqualFold(value, "ON")
	}
	if err := rows.Err(); err != nil {
		return req, safeError(err)
	}
	return req, nil
}

func (s *Service) PreviewAccess(req AccessRequest) CreatePreview {
	c, fail := s.connection(req.ConnectionID)
	if fail != nil {
		return CreatePreview{Error: fail}
	}
	req, fail = accessGrantMode(c, req)
	if fail != nil {
		return CreatePreview{Error: fail}
	}
	return accessSQL(c.info.Engine, req, true)
}

func (s *Service) StartAccess(req AccessRequest) ActionReply {
	c, fail := s.connection(req.ConnectionID)
	if fail != nil {
		return ActionReply{Error: fail}
	}
	req, fail = accessGrantMode(c, req)
	if fail != nil {
		return ActionReply{Error: fail}
	}
	return s.startTableDDL(req.ConnectionID, func(engine string) CreatePreview { return accessSQL(engine, req, false) },
		"Account or permission updated.", "access_unknown", "The server outcome could not be confirmed. Check the account before retrying.")
}

type AccessCheckReply struct {
	Granted []string `json:"granted"`
	Allowed bool     `json:"allowed"`
	Direct  bool     `json:"direct"`
	Error   *Failure `json:"error"`
}

func (s *Service) CheckAccess(req AccessRequest) AccessCheckReply {
	c, fail := s.connection(req.ConnectionID)
	if fail != nil {
		return AccessCheckReply{Error: fail}
	}
	req.Action = "grant"
	req, fail = accessGrantMode(c, req)
	if fail != nil {
		return AccessCheckReply{Error: fail}
	}
	if validation := accessSQL(c.info.Engine, req, true).Error; validation != nil {
		return AccessCheckReply{Error: validation}
	}
	ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
	defer cancel()
	reply := AccessCheckReply{Direct: c.info.Engine != enginePostgres, Granted: []string{}}
	privileges := req.selectedPrivileges()
	for _, privilege := range privileges {
		req.Privilege = privilege
		allowed, err := checkPrivilege(ctx, c, req)
		if err != nil {
			return AccessCheckReply{Error: safeError(err)}
		}
		if allowed {
			reply.Granted = append(reply.Granted, privilege)
		}
	}
	reply.Allowed = len(reply.Granted) == len(privileges)
	return reply
}

func checkPrivilege(ctx context.Context, c *connection, req AccessRequest) (bool, error) {
	var allowed bool
	if c.info.Engine == enginePostgres {
		predicate := map[string]string{"database": "has_database_privilege", "schema": "has_schema_privilege", "table": "has_table_privilege", "sequence": "has_sequence_privilege"}[req.Scope]
		target := req.Schema
		if req.Scope == "table" || req.Scope == "sequence" {
			target = qualifiedTableName(enginePostgres, req.Schema, req.Object)
		}
		err := c.db.QueryRowContext(ctx, "SELECT pg_catalog."+predicate+"($1::text,$2::text,$3::text)", req.Role, target, req.Privilege).Scan(&allowed)
		return allowed, err
	}
	grantee := "'" + strings.ReplaceAll(req.Role, "'", "''") + "'@'" + strings.ReplaceAll(req.Host, "'", "''") + "'"
	statement := `SELECT EXISTS (
   SELECT 1 FROM information_schema.USER_PRIVILEGES WHERE GRANTEE=? AND PRIVILEGE_TYPE=?
   UNION ALL SELECT 1 FROM information_schema.SCHEMA_PRIVILEGES WHERE GRANTEE=? AND PRIVILEGE_TYPE=? AND (BINARY TABLE_SCHEMA=BINARY ? OR BINARY TABLE_SCHEMA=BINARY ?)`
	escaped := req.Schema
	if !req.literalDatabaseGrants {
		escaped = escapeDatabaseGrantPattern(req.Schema)
	}
	args := []any{grantee, req.Privilege, grantee, req.Privilege, req.Schema, escaped}
	if req.Scope == "table" {
		statement += ` UNION ALL SELECT 1 FROM information_schema.TABLE_PRIVILEGES WHERE GRANTEE=? AND PRIVILEGE_TYPE=? AND TABLE_SCHEMA=? AND TABLE_NAME=?`
		args = append(args, grantee, req.Privilege, req.Schema, req.Object)
	}
	err := c.db.QueryRowContext(ctx, statement+")", args...).Scan(&allowed)
	return allowed, err
}

type AccountClientHostReply struct {
	Host  string   `json:"host"`
	Error *Failure `json:"error"`
}

func (s *Service) AccountClientHost(connectionID string) AccountClientHostReply {
	c, fail := s.connection(connectionID)
	if fail != nil {
		return AccountClientHostReply{Error: fail}
	}
	if c.info.Engine == enginePostgres {
		return AccountClientHostReply{}
	}
	ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
	defer cancel()
	var host string
	if err := c.db.QueryRowContext(ctx, "SELECT SUBSTRING_INDEX(USER(), '@', -1)").Scan(&host); err != nil {
		return AccountClientHostReply{Error: safeError(err)}
	}
	// Offer a specific host only. An empty value or a wildcard must be entered
	// deliberately as part of the administrator's account policy.
	if len(host) > 255 || strings.TrimSpace(host) == "" || strings.ContainsAny(host, "\x00\\%_") {
		return AccountClientHostReply{Error: failure("client_host", "Enter the client host permitted for this account.")}
	}
	return AccountClientHostReply{Host: host}
}
