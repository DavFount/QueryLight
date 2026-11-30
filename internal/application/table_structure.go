package application

import (
	"context"
	"database/sql"
	"time"
)

type StructureColumn struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Nullable   bool   `json:"nullable"`
	Default    string `json:"default"`
	HasDefault bool   `json:"hasDefault"`
}
type StructureKey struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Columns string `json:"columns"`
}
type StructureReply struct {
	Owner       string            `json:"owner"`
	Columns     []StructureColumn `json:"columns"`
	Constraints []StructureKey    `json:"constraints"`
	Indexes     []StructureKey    `json:"indexes"`
	Error       *Failure          `json:"error"`
}

func (s *Service) GetTableStructure(connectionID, schema, table string) StructureReply {
	c, fail := s.connection(connectionID)
	if fail != nil {
		return StructureReply{Error: fail}
	}
	if !validTableNames(c.info.Engine, schema, table) {
		return StructureReply{Error: invalidTableNames().Error}
	}
	ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
	defer cancel()
	columnSQL := `SELECT COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,LEFT(COALESCE(COLUMN_DEFAULT,''),4097),COLUMN_DEFAULT IS NOT NULL
 FROM information_schema.COLUMNS WHERE BINARY TABLE_SCHEMA=BINARY ? AND BINARY TABLE_NAME=BINARY ? ORDER BY ORDINAL_POSITION LIMIT 257`
	constraintsSQL := `SELECT tc.CONSTRAINT_NAME,tc.CONSTRAINT_TYPE,COALESCE(GROUP_CONCAT(k.COLUMN_NAME ORDER BY k.ORDINAL_POSITION SEPARATOR ', '),'')
 FROM information_schema.TABLE_CONSTRAINTS tc LEFT JOIN information_schema.KEY_COLUMN_USAGE k
 ON k.CONSTRAINT_SCHEMA=tc.CONSTRAINT_SCHEMA AND k.CONSTRAINT_NAME=tc.CONSTRAINT_NAME
 AND k.TABLE_SCHEMA=tc.TABLE_SCHEMA AND k.TABLE_NAME=tc.TABLE_NAME
 WHERE BINARY tc.TABLE_SCHEMA=BINARY ? AND BINARY tc.TABLE_NAME=BINARY ?
 GROUP BY tc.CONSTRAINT_NAME,tc.CONSTRAINT_TYPE ORDER BY tc.CONSTRAINT_NAME LIMIT 257`
	indexesSQL := `SELECT INDEX_NAME,IF(NON_UNIQUE=0,'Unique','Index'),COALESCE(GROUP_CONCAT(COLUMN_NAME ORDER BY SEQ_IN_INDEX SEPARATOR ', '),'')
 FROM information_schema.STATISTICS WHERE BINARY TABLE_SCHEMA=BINARY ? AND BINARY TABLE_NAME=BINARY ?
 GROUP BY INDEX_NAME,NON_UNIQUE ORDER BY INDEX_NAME LIMIT 257`
	if c.info.Engine == enginePostgres {
		columnSQL = `SELECT a.attname,pg_catalog.format_type(a.atttypid,a.atttypmod),
  CASE WHEN a.attnotnull THEN 'NO' ELSE 'YES' END,
  LEFT(COALESCE(pg_catalog.pg_get_expr(d.adbin,d.adrelid),''),4097),d.adbin IS NOT NULL
  FROM pg_catalog.pg_class t JOIN pg_catalog.pg_namespace n ON n.oid=t.relnamespace
  JOIN pg_catalog.pg_attribute a ON a.attrelid=t.oid
  LEFT JOIN pg_catalog.pg_attrdef d ON d.adrelid=t.oid AND d.adnum=a.attnum
  WHERE n.nspname=$1 AND t.relname=$2 AND a.attnum>0 AND NOT a.attisdropped ORDER BY a.attnum LIMIT 257`
		constraintsSQL = `SELECT k.conname,CASE k.contype WHEN 'p' THEN 'PRIMARY KEY' WHEN 'u' THEN 'UNIQUE' WHEN 'f' THEN 'FOREIGN KEY'
   WHEN 'c' THEN 'CHECK' WHEN 'x' THEN 'EXCLUSION' ELSE 'CONSTRAINT' END,
   COALESCE((SELECT string_agg(a.attname,', ' ORDER BY p.ordinality)
   FROM unnest(k.conkey) WITH ORDINALITY p(attnum,ordinality)
   JOIN pg_catalog.pg_attribute a ON a.attrelid=t.oid AND a.attnum=p.attnum),'')
   FROM pg_catalog.pg_constraint k JOIN pg_catalog.pg_class t ON t.oid=k.conrelid
   JOIN pg_catalog.pg_namespace n ON n.oid=t.relnamespace
   WHERE n.nspname=$1 AND t.relname=$2 ORDER BY k.conname LIMIT 257`
		indexesSQL = `SELECT i.relname,CASE WHEN x.indisunique THEN 'Unique' ELSE 'Index' END,
   COALESCE((SELECT string_agg(pg_catalog.pg_get_indexdef(i.oid,p,true),', ' ORDER BY p)
   FROM generate_series(1,x.indnkeyatts) p),'')
   FROM pg_catalog.pg_index x JOIN pg_catalog.pg_class t ON t.oid=x.indrelid
   JOIN pg_catalog.pg_namespace n ON n.oid=t.relnamespace JOIN pg_catalog.pg_class i ON i.oid=x.indexrelid
   WHERE n.nspname=$1 AND t.relname=$2 ORDER BY i.relname LIMIT 257`
	}
	tx, err := c.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return StructureReply{Error: safeError(err)}
	}
	defer tx.Rollback()
	if err = lockTableDefinition(ctx, tx, qualifiedTableName(c.info.Engine, schema, table)); err != nil {
		return StructureReply{Error: safeError(err)}
	}
	reply := StructureReply{Columns: []StructureColumn{}, Constraints: []StructureKey{}, Indexes: []StructureKey{}}
	if c.info.Engine == enginePostgres {
		if err := tx.QueryRowContext(ctx, `SELECT pg_catalog.pg_get_userbyid(c.relowner) FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname=$1 AND c.relname=$2`, schema, table).Scan(&reply.Owner); err != nil {
			return StructureReply{Error: safeError(err)}
		}
	}
	read := func(statement string, scan func(*sql.Rows) error) error {
		rows, err := tx.QueryContext(ctx, statement, schema, table)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := scan(rows); err != nil {
				return err
			}
		}
		return rows.Err()
	}
	if err := read(columnSQL, func(row *sql.Rows) error {
		var col StructureColumn
		var nullable string
		if len(reply.Columns) >= MaxColumns {
			return errResultLimit
		}
		if err := row.Scan(&col.Name, &col.Type, &nullable, &col.Default, &col.HasDefault); err != nil {
			return err
		}
		col.Nullable = nullable == "YES"
		if len(col.Default) > 4096 {
			characters := []rune(col.Default)
			if len(characters) > 4096 {
				col.Default = string(characters[:4096]) + "…"
			}
		}
		reply.Columns = append(reply.Columns, col)
		return nil
	}); err != nil {
		return StructureReply{Error: safeError(err)}
	}
	for _, group := range []struct {
		sql    string
		target *[]StructureKey
	}{{constraintsSQL, &reply.Constraints}, {indexesSQL, &reply.Indexes}} {
		if err := read(group.sql, func(row *sql.Rows) error {
			var item StructureKey
			if len(*group.target) >= MaxColumns {
				return errResultLimit
			}
			if err := row.Scan(&item.Name, &item.Kind, &item.Columns); err != nil {
				return err
			}
			*group.target = append(*group.target, item)
			return nil
		}); err != nil {
			return StructureReply{Error: safeError(err)}
		}
	}
	return reply
}
