package application

import (
	"context"
	"crypto/tls"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/stdlib"
	values "querylight/internal/database"
)

const engineMySQL = "mysql"
const enginePostgres = "postgresql"

const postgresSchemas = `SELECT nspname FROM pg_catalog.pg_namespace
	WHERE pg_catalog.has_schema_privilege(oid, 'USAGE')
	  AND nspname <> 'information_schema' AND left(nspname, 3) <> 'pg_'
	ORDER BY (nspname = 'public') DESC, nspname LIMIT 2001`

const postgresTables = `SELECT table_name,table_type FROM information_schema.tables
	WHERE table_schema=$1 ORDER BY table_name LIMIT 2001`

func postgresConnector(cfg ConnectionConfig) (driver.Connector, error) {
	config, err := postgresConfig(cfg)
	if err != nil {
		return nil, err
	}
	return stdlib.GetConnector(*config), nil
}

func postgresConfig(cfg ConnectionConfig) (*pgx.ConnConfig, error) {
	// Parse a fixed configuration to initialize pgx, then assign application
	// settings directly. User input never becomes a connection string.
	config, err := pgx.ParseConfig("host=127.0.0.1 port=5432 user=querylight dbname=postgres password=initialization-only sslmode=disable target_session_attrs=any")
	if err != nil {
		return nil, err
	}
	config.Host, config.Port = cfg.Host, uint16(cfg.Port)
	config.User, config.Password, config.Database = cfg.User, cfg.Password, cfg.Database
	config.ConnectTimeout = 8 * time.Second
	config.Fallbacks = nil
	config.ValidateConnect = nil
	config.TLSConfig = nil
	config.SSLNegotiation = "postgres"
	config.SSLCertMode = "disable"
	config.ChannelBinding = "prefer"
	config.RequireAuth = ""
	config.MinProtocolVersion, config.MaxProtocolVersion = "3.0", "3.0"
	config.RuntimeParams = map[string]string{"client_encoding": "UTF8", "application_name": "Querylight"}
	config.MaxProtocolMessageBodyLen = 8 * 1024 * 1024
	if cfg.TLS {
		config.TLSConfig = &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}
	}
	return config, nil
}

func postgresFailure(err error) *Failure {
	var bodyLimit *pgproto3.ExceededMaxBodyLenErr
	if errors.As(err, &bodyLimit) {
		return failure("limit", "PostgreSQL returned a message larger than the 8 MiB protocol limit. Select smaller values or fewer columns.")
	}
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return nil
	}
	switch pg.Code {
	case "28P01", "28000":
		return failure("authentication", "Authentication failed. Check the username and password.")
	case "42501":
		return failure("permission", "This account does not have permission for that action.")
	case "3D000", "3F000":
		return failure("schema", "The selected database or schema does not exist or is unavailable.")
	case "42601":
		return failure("sql", "PostgreSQL rejected the SQL syntax. Run one statement at a time.")
	case "2BP01":
		return failure("dependency", "Other database objects depend on this table. Resolve those dependencies before deleting it.")
	case "42P01":
		return failure("table", "The referenced table does not exist.")
	case "23505":
		return failure("constraint", "A unique key value already exists.")
	case "57014":
		return failure("cancelled", "PostgreSQL cancelled the operation.")
	default:
		if len(pg.Code) != 5 || strings.ContainsFunc(pg.Code, func(r rune) bool {
			return (r < '0' || r > '9') && (r < 'A' || r > 'Z')
		}) {
			return failure("database", "PostgreSQL rejected the operation.")
		}
		return failure("database", fmt.Sprintf("PostgreSQL rejected the operation (SQLSTATE %s).", pg.Code))
	}
}

func postgresErrorKeepsSession(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Severity != "FATAL" && pg.Severity != "PANIC" && !strings.HasPrefix(pg.Code, "08")
}

func setPostgresEditorSchema(ctx context.Context, conn *sql.Conn, schema string) error {
	// PostgreSQL implicitly searches pg_catalog first. Keep pg_temp last and
	// make the selected schema the default for unqualified object creation.
	const statement = `SELECT pg_catalog.set_config('search_path', pg_catalog.quote_ident(nspname) || ', pg_temp', false)
		FROM pg_catalog.pg_namespace WHERE nspname=$1 AND pg_catalog.has_schema_privilege(oid, 'USAGE')`
	var path string
	err := conn.QueryRowContext(ctx, statement, schema).Scan(&path)
	if errors.Is(err, sql.ErrNoRows) {
		return &pgconn.PgError{Code: "3F000"}
	}
	return err
}

func inspectPostgres(ctx context.Context, db *sql.DB, schema, table string, preview PostgresPreviewRequest) (*QueryResult, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	relation := pgx.Identifier{schema, table}.Sanitize()
	if err := lockTableDefinition(ctx, tx, relation); err != nil {
		return nil, err
	}
	metadata, err := postgresTableMetadata(ctx, tx, schema, table)
	if err != nil {
		return nil, err
	}
	columns := make(map[string]bool, len(metadata.Columns))
	for _, column := range metadata.Columns {
		columns[column.Name] = true
	}
	if metadata.EditCandidate || metadata.InsertCandidate || metadata.DeleteCandidate {
		relation = "ONLY " + relation
	}
	statement, params, err := postgresPreviewSQL(relation, columns, metadata.PrimaryKey, preview)
	if err != nil {
		return nil, err
	}
	result, err := executePostgres(ctx, conn, statement, "rows", params...)
	if err != nil {
		var pg *pgconn.PgError
		if preview.SortColumn != "" && errors.As(err, &pg) && pg.Code == "42883" {
			return nil, errPreviewSortType
		}
		return nil, err
	}
	result.Table = metadata
	result.Notice = "Table preview · first 500 rows."
	if len(metadata.PrimaryKey) != 0 {
		size := preview.PageSize
		if size != 0 && len(result.Rows) > size {
			result.Rows = result.Rows[:size]
			result.Truncated = true
		}
		if result.Truncated && len(result.Rows) > 0 && preview.Offset+len(result.Rows) <= maxPreviewOffset {
			result.NextOffset = preview.Offset + len(result.Rows)
		}
		if len(result.Rows) > 0 {
			result.Notice = fmt.Sprintf("Table preview · rows %d–%d.", preview.Offset+1, preview.Offset+len(result.Rows))
		} else {
			result.Notice = "Table preview · no rows on this page."
		}
		if result.Truncated && result.NextOffset == 0 {
			result.Notice += " Preview limit reached. Use filters to narrow the result."
		}
	}
	if len(metadata.PrimaryKey) == 0 {
		result.Notice += " No primary key: order may change."
	}
	return result, nil
}

func executePostgres(ctx context.Context, conn *sql.Conn, text, mode string, params ...[]byte) (result *QueryResult, err error) {
	result, _, err = executePostgresWithState(ctx, conn, text, mode, params...)
	return result, err
}

func executePostgresWithState(ctx context.Context, conn *sql.Conn, text, mode string, params ...[]byte) (result *QueryResult, state string, err error) {
	err = conn.Raw(func(raw any) error {
		driverConn, ok := raw.(*stdlib.Conn)
		if !ok {
			return errors.New("unexpected PostgreSQL connection driver")
		}
		result, err = readPostgresResult(ctx, driverConn.Conn(), text, mode, params)
		switch driverConn.Conn().PgConn().TxStatus() {
		case 'I':
			state = "idle"
		case 'T':
			state = "open"
		case 'E':
			state = "failed"
		}
		return err
	})
	return result, state, err
}

func readPostgresResult(ctx context.Context, conn *pgx.Conn, text, mode string, params [][]byte) (*QueryResult, error) {
	// Extended protocol accepts one SQL statement. Text-format fields keep
	// exact server representations even for numeric, temporal, and custom types.
	reader := conn.PgConn().ExecParams(ctx, text, params, nil, nil, nil)
	defer reader.Close()
	result := &QueryResult{Columns: []Column{}, Rows: [][]Cell{}}
	if mode == "statement" {
		tag, err := reader.Close()
		if err != nil {
			return nil, err
		}
		result.AffectedRows = strconv.FormatInt(tag.RowsAffected(), 10)
		result.Notice = "Statement executed. No automatic retry."
		return result, nil
	}

	fields := reader.FieldDescriptions()
	if len(fields) > MaxColumns {
		return nil, errResultLimit
	}
	for _, field := range fields {
		name := fmt.Sprintf("OID %d", field.DataTypeOID)
		if t, ok := conn.TypeMap().TypeForOID(field.DataTypeOID); ok {
			name = t.Name
		}
		result.Columns = append(result.Columns, Column{Name: field.Name, Type: name})
	}
	if len(fields) == 0 {
		result.Notice = "No result columns. For affected-row counts choose Statement mode before execution. SQL has already run; it was not retried."
	}
	encoded, _ := json.Marshal(result)
	used := len(encoded) + 1024
	if used > MaxResultBytes {
		return nil, errResultLimit
	}
	for reader.NextRow() {
		if len(result.Rows) >= MaxRows {
			result.Truncated = true
			break
		}
		raw := reader.Values()
		if len(raw) != len(result.Columns) {
			return nil, errors.New("PostgreSQL returned an invalid row")
		}
		cells := make([]Cell, len(raw))
		for i, value := range raw {
			cells[i] = postgresCell(value, fields[i].DataTypeOID, result.Columns[i].Type)
		}
		b, _ := json.Marshal(cells)
		if used+len(b)+1 > MaxResultBytes {
			result.Truncated = true
			break
		}
		used += len(b) + 1
		result.Rows = append(result.Rows, cells)
	}
	if _, err := reader.Close(); err != nil {
		return nil, err
	}
	return result, nil
}

func postgresCell(raw []byte, oid uint32, typeName string) Cell {
	if raw == nil {
		return Cell{Kind: "null"}
	}
	databaseType := ""
	switch oid {
	case pgtype.Int2OID, pgtype.Int4OID, pgtype.Int8OID, pgtype.OIDOID:
		databaseType = "BIGINT"
	case pgtype.NumericOID:
		databaseType = "DECIMAL"
	case pgtype.Float4OID, pgtype.Float8OID:
		databaseType = "DOUBLE"
	case pgtype.DateOID, pgtype.TimeOID, pgtype.TimetzOID, pgtype.TimestampOID, pgtype.TimestamptzOID, pgtype.IntervalOID:
		databaseType = "TIMESTAMP"
	case pgtype.JSONOID, pgtype.JSONBOID:
		databaseType = "JSON"
	case pgtype.BoolOID, pgtype.UUIDOID, pgtype.TextOID, pgtype.VarcharOID, pgtype.BPCharOID,
		pgtype.NameOID, pgtype.InetOID, pgtype.CIDROID, pgtype.BitOID, pgtype.VarbitOID:
		databaseType = "TEXT"
	case pgtype.ByteaOID:
		databaseType = "BINARY"
		decoded, ok := postgresBytea(raw)
		if ok {
			raw = decoded
		} else {
			databaseType = ""
		}
	default:
		// Built-in arrays are shown in their exact PostgreSQL text syntax.
		if strings.HasPrefix(typeName, "_") {
			databaseType = "TEXT"
		}
	}
	kind, value, unavailable, length := values.Value(raw, databaseType)
	return Cell{Kind: kind, Value: value, Unavailable: unavailable, ByteLength: length}
}

func postgresBytea(raw []byte) ([]byte, bool) {
	if len(raw) >= 2 && raw[0] == '\\' && raw[1] == 'x' {
		value := make([]byte, hex.DecodedLen(len(raw)-2))
		_, err := hex.Decode(value, raw[2:])
		return value, err == nil
	}
	// bytea_output can be changed by SQL on the editor session.
	value := make([]byte, 0, len(raw))
	for len(raw) > 0 {
		if raw[0] != '\\' {
			value = append(value, raw[0])
			raw = raw[1:]
		} else if len(raw) >= 2 && raw[1] == '\\' {
			value = append(value, '\\')
			raw = raw[2:]
		} else if len(raw) >= 4 && raw[1] >= '0' && raw[1] <= '3' &&
			raw[2] >= '0' && raw[2] <= '7' && raw[3] >= '0' && raw[3] <= '7' {
			value = append(value, (raw[1]-'0')<<6|(raw[2]-'0')<<3|(raw[3]-'0'))
			raw = raw[4:]
		} else {
			return nil, false
		}
	}
	return value, true
}
