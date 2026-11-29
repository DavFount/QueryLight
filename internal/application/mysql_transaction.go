package application

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
)

// MySQL's driver does not expose the protocol transaction flag. A uniquely
// named, empty savepoint can be released only if the transaction retained it.
func mysqlTransactionState(ctx context.Context, conn *sql.Conn, mariaDB bool) (string, error) {
	if mariaDB {
		var active bool
		if err := conn.QueryRowContext(ctx, "SELECT @@in_transaction").Scan(&active); err != nil {
			return "", err
		}
		if active {
			return "open", nil
		}
		return "idle", nil
	}
	marker := "querylight_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := conn.ExecContext(ctx, "SAVEPOINT "+marker); err != nil {
		return "", err
	}
	if _, err := conn.ExecContext(ctx, "RELEASE SAVEPOINT "+marker); err != nil {
		var serverError *mysql.MySQLError
		if errors.As(err, &serverError) && serverError.Number == 1305 {
			return "idle", nil
		}
		return "", err
	}
	return "open", nil
}

func mysqlMayStartTransaction(statement string) bool {
	fields := strings.Fields(statement)
	if len(fields) == 0 {
		return false
	}
	switch strings.ToUpper(strings.TrimSuffix(fields[0], ";")) {
	case "BEGIN", "START", "SET", "XA":
		return true
	default:
		return false
	}
}
