package application

import (
	"context"
	"strconv"
	"strings"
	"time"
)

type ColumnTypeChoice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}
type ColumnTypesReply struct {
	Types []ColumnTypeChoice `json:"types"`
	Error *Failure           `json:"error"`
}

const postgresColumnTypeCatalog = ` FROM pg_catalog.pg_type t
 JOIN pg_catalog.pg_namespace n ON n.oid=t.typnamespace
 WHERE t.typisdefined AND t.typtype IN ('b','c','d','e','r','m')
 AND pg_catalog.has_type_privilege(t.oid, 'USAGE')
 AND n.nspname NOT LIKE 'pg_toast%' AND n.nspname NOT LIKE 'pg_temp_%'`

func (s *Service) ListColumnTypes(connectionID string) ColumnTypesReply {
	c, fail := s.connection(connectionID)
	if fail != nil {
		return ColumnTypesReply{Error: fail}
	}
	reply := ColumnTypesReply{Types: []ColumnTypeChoice{}}
	if c.info.Engine != enginePostgres {
		return reply
	}
	ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
	defer cancel()
	rows, err := c.db.QueryContext(ctx, `SELECT t.oid::text, n.nspname, t.typname`+
		postgresColumnTypeCatalog+` ORDER BY (n.nspname='pg_catalog'),n.nspname,t.typname LIMIT 2001`)
	if err != nil {
		return ColumnTypesReply{Error: safeError(err)}
	}
	defer rows.Close()
	for rows.Next() {
		var oid, schema, name string
		if err := rows.Scan(&oid, &schema, &name); err != nil {
			return ColumnTypesReply{Error: safeError(err)}
		}
		if len(reply.Types) >= 2000 {
			return ColumnTypesReply{Error: failure("limit", "The type catalog exceeds 2,000 available entries.")}
		}
		reply.Types = append(reply.Types, ColumnTypeChoice{Value: "@" + oid, Label: schema + "." + name})
	}
	if err := rows.Err(); err != nil {
		return ColumnTypesReply{Error: safeError(err)}
	}
	return reply
}

func (s *Service) resolveColumnTypes(connectionID string, columns []CreateColumn) ([]CreateColumn, *Failure) {
	if len(columns) > 64 {
		return nil, failure("limit", "A table definition supports up to 64 columns.")
	}
	resolved := append([]CreateColumn{}, columns...)
	var c *connection
	for i := range resolved {
		col := &resolved[i]
		if !strings.HasPrefix(col.Type, "@") {
			continue
		}
		oid, err := strconv.ParseUint(strings.TrimPrefix(col.Type, "@"), 10, 32)
		if err != nil {
			return nil, failure("validation", "Choose a PostgreSQL type from the catalog.")
		}
		if c == nil {
			var fail *Failure
			c, fail = s.connection(connectionID)
			if fail != nil {
				return nil, fail
			}
			if c.info.Engine != enginePostgres {
				return nil, failure("validation", "Catalog types require PostgreSQL.")
			}
		}
		ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
		var schema, name string
		err = c.db.QueryRowContext(ctx, `SELECT n.nspname,t.typname`+postgresColumnTypeCatalog+` AND t.oid=$1`, uint32(oid)).Scan(&schema, &name)
		cancel()
		if err != nil {
			return nil, failure("type_unavailable", "The selected PostgreSQL type is no longer available.")
		}
		col.catalogType = qualifiedTableName(enginePostgres, schema, name)
	}
	return resolved, nil
}
