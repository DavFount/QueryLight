package application

import (
	"context"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type ColumnTypeChoice struct {
	Value    string `json:"value"`
	Label    string `json:"label"`
	Group    string `json:"group"`
	Argument string `json:"argument"`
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
		reply.Types = mysqlColumnTypes(c.info.Version)
		return reply
	}
	reply.Types = typeGroup("Common", "bigint boolean bytea date integer interval json jsonb numeric smallint text uuid", "")
	reply.Types = append(reply.Types, ColumnTypeChoice{Value: "varchar", Label: "varchar", Group: "Common", Argument: "length"},
		ColumnTypeChoice{Value: "char", Label: "char", Group: "Common", Argument: "length"}, ColumnTypeChoice{Value: "decimal", Label: "decimal", Group: "Common", Argument: "precision"})
	ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
	defer cancel()
	rows, err := c.db.QueryContext(ctx, `SELECT t.oid::text, n.nspname, t.typname, pg_catalog.format_type(t.oid,NULL)`+
		postgresColumnTypeCatalog+` ORDER BY (n.nspname='pg_catalog'),n.nspname,t.typname LIMIT 2001`)
	if err != nil {
		return ColumnTypesReply{Error: safeError(err)}
	}
	defer rows.Close()
	catalogCount := 0
	for rows.Next() {
		var oid, schema, name, display string
		if err := rows.Scan(&oid, &schema, &name, &display); err != nil {
			return ColumnTypesReply{Error: safeError(err)}
		}
		catalogCount++
		if catalogCount > 2000 {
			return ColumnTypesReply{Error: failure("limit", "The type catalog exceeds 2,000 available entries.")}
		}
		group := schema
		if schema == "pg_catalog" {
			group = "PostgreSQL built-ins"
		} else {
			display = schema + "." + name
		}
		reply.Types = append(reply.Types, ColumnTypeChoice{Value: "@" + oid, Label: display, Group: group})
	}
	if err := rows.Err(); err != nil {
		return ColumnTypesReply{Error: safeError(err)}
	}
	return reply
}

func typeGroup(group, values, argument string) []ColumnTypeChoice {
	choices := []ColumnTypeChoice{}
	for _, value := range strings.Fields(values) {
		choices = append(choices, ColumnTypeChoice{Value: value, Label: value, Group: group, Argument: argument})
	}
	return choices
}

var versionNumbers = regexp.MustCompile(`^[0-9]+\.[0-9]+`)

func mysqlColumnTypes(version string) []ColumnTypeChoice {
	maria := strings.Contains(strings.ToLower(version), "mariadb")
	number := versionNumbers.FindString(strings.TrimPrefix(version, "5.5.5-"))
	majorText, minorText, _ := strings.Cut(number, ".")
	major, _ := strconv.Atoi(majorText)
	minor, _ := strconv.Atoi(minorText)
	atLeast := func(a, b int) bool { return major > a || major == a && minor >= b }
	types := typeGroup("Numeric", "tinyint smallint mediumint integer bigint boolean real float double", "")
	types = append(types, typeGroup("Numeric", "bit", "length")...)
	types = append(types, typeGroup("Numeric", "decimal numeric", "precision")...)
	types = append(types, typeGroup("Date and time", "date year", "")...)
	types = append(types, typeGroup("Date and time", "time datetime timestamp", "fraction")...)
	types = append(types, typeGroup("Character and binary", "char varchar binary varbinary", "length")...)
	types = append(types, typeGroup("Character and binary", "tinytext text mediumtext longtext tinyblob blob mediumblob longblob", "")...)
	types = append(types, typeGroup("Character and binary", "enum set", "members")...)
	types = append(types, typeGroup("Spatial", "geometry point linestring polygon multipoint multilinestring multipolygon geometrycollection", "")...)
	if maria && atLeast(10, 2) || !maria && atLeast(5, 7) {
		types = append(types, typeGroup("Other", "json", "")...)
	}
	if maria && atLeast(10, 5) {
		types = append(types, typeGroup("Other", "inet6", "")...)
	}
	if maria && atLeast(10, 7) {
		types = append(types, typeGroup("Other", "uuid", "")...)
	}
	if maria && atLeast(10, 10) {
		types = append(types, typeGroup("Other", "inet4", "")...)
	}
	if maria && atLeast(11, 7) || !maria && atLeast(9, 0) {
		types = append(types, typeGroup("Other", "vector", "length")...)
	}
	if maria && atLeast(12, 3) {
		types = append(types, typeGroup("Other", "xmltype", "")...)
	}
	sort.SliceStable(types, func(i, j int) bool {
		return types[i].Group < types[j].Group || types[i].Group == types[j].Group && types[i].Label < types[j].Label
	})
	return types
}

func (s *Service) resolveColumnTypes(connectionID string, columns []CreateColumn) ([]CreateColumn, *Failure) {
	if len(columns) > 64 {
		return nil, failure("limit", "A table definition supports up to 64 columns.")
	}
	resolved := append([]CreateColumn{}, columns...)
	c, fail := s.connection(connectionID)
	if fail != nil {
		return nil, fail
	}
	var mysqlTypes []ColumnTypeChoice
	if c.info.Engine != enginePostgres {
		mysqlTypes = mysqlColumnTypes(c.info.Version)
	}
	for i := range resolved {
		col := &resolved[i]
		if !strings.HasPrefix(col.Type, "@") {
			if c.info.Engine != enginePostgres {
				base, _, _ := strings.Cut(strings.TrimSuffix(col.Type, " unsigned"), "(")
				found := false
				for _, choice := range mysqlTypes {
					if choice.Value == base {
						found = true
						break
					}
				}
				if !found && base != "int" {
					return nil, failure("type_unavailable", "Choose a column type available on the connected server.")
				}
			}
			continue
		}
		oid, err := strconv.ParseUint(strings.TrimPrefix(col.Type, "@"), 10, 32)
		if err != nil {
			return nil, failure("validation", "Choose a PostgreSQL type from the catalog.")
		}
		if c.info.Engine != enginePostgres {
			return nil, failure("validation", "Catalog types require PostgreSQL.")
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
