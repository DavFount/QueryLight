package application

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func checkMySQLForeignKey(c *connection, req TableDesignRequest) *Failure {
	if designTableSQL(c.info.Engine, req).Error != nil {
		return nil
	}
	childName := req.Existing
	if len(req.Columns) == 1 {
		childName = req.Columns[0]
	}
	ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
	defer cancel()
	type field struct{ typ, definition, charset, collation string }
	read := func(schema, table, column string) (field, error) {
		var f field
		err := c.db.QueryRowContext(ctx, `SELECT DATA_TYPE,COLUMN_TYPE,COALESCE(CHARACTER_SET_NAME,''),COALESCE(COLLATION_NAME,'')
   FROM information_schema.COLUMNS WHERE BINARY TABLE_SCHEMA=BINARY ? AND BINARY TABLE_NAME=BINARY ? AND BINARY COLUMN_NAME=BINARY ?`,
			schema, table, column).Scan(&f.typ, &f.definition, &f.charset, &f.collation)
		return f, err
	}
	child, err := read(req.Schema, req.Table, childName)
	if err != nil {
		return failure("foreign_key", "The child column could not be read. Refresh the table structure and verify the column name.")
	}
	parent, err := read(req.ReferenceSchema, req.ReferenceTable, req.ReferenceColumn)
	if err != nil {
		return failure("foreign_key", "The referenced column could not be read. Verify the referenced table and column names.")
	}
	childInteger, parentInteger := mysqlInsertType(child.typ) == "integer", mysqlInsertType(parent.typ) == "integer"
	incompatible := strings.HasSuffix(child.typ, "text") || strings.HasSuffix(parent.typ, "text") ||
		strings.HasSuffix(child.typ, "blob") || strings.HasSuffix(parent.typ, "blob") ||
		(childInteger || parentInteger) && (child.typ != parent.typ || strings.Contains(child.definition, " unsigned") != strings.Contains(parent.definition, " unsigned"))
	if incompatible {
		return failure("foreign_key_type", fmt.Sprintf("Column %s is %s and the referenced column %s is %s. Choose compatible types. Integer foreign keys must match in size and signedness.", childName, child.definition, req.ReferenceColumn, parent.definition))
	}
	if child.charset != "" && parent.charset != "" && (child.charset != parent.charset || child.collation != parent.collation) {
		return failure("foreign_key_type", "The text columns use different character sets or collations. Choose columns with matching definitions.")
	}
	return nil
}
