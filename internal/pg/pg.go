// Package pg holds what the app and the sqlgarden CLI share when they send SQL
// to a Postgres server as it's written.
package pg

import (
	"database/sql/driver"
	"encoding/hex"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgconn/ctxwatch"
	"github.com/jackc/pgx/v5/pgtype"
)

// Harden sets what running someone's SQL relies on, whatever the connection
// string says.
func Harden(cfg *pgx.ConnConfig) {
	// The extended protocol takes one statement per call, so SQL can't end a
	// read-only transaction and carry on.
	cfg.DefaultQueryExecMode = pgx.QueryExecModeExec
	// Cancelling tells the server to stop, not just this end.
	cfg.BuildContextWatcherHandler = func(c *pgconn.PgConn) ctxwatch.Handler {
		return &pgconn.CancelRequestContextWatcherHandler{Conn: c, DeadlineDelay: 3 * time.Second}
	}
}

// Value turns a scanned value into one that prints and encodes as JSON.
func Value(v any) any {
	switch val := v.(type) {
	case nil, bool, string, int16, int32, int64, map[string]any:
		return val
	case float32:
		return pgFloat(float64(val))
	case float64:
		return pgFloat(val)
	case time.Time:
		return val.Format(time.RFC3339Nano)
	case []byte:
		return `\x` + hex.EncodeToString(val)
	case [16]byte:
		return fmt.Sprintf("%x-%x-%x-%x-%x", val[0:4], val[4:6], val[6:8], val[8:10], val[10:16])
	case []any:
		out := make([]any, len(val))
		for i, x := range val {
			out[i] = Value(x)
		}
		return out
	case pgtype.Numeric:
		f, err := val.Float64Value()
		if err != nil || !f.Valid {
			return nil
		}
		return pgFloat(f.Float64)
	case driver.Valuer: // intervals, ranges and the like, as Postgres writes them
		s, err := val.Value()
		if err != nil {
			return fmt.Sprint(val)
		}
		return s
	case fmt.Stringer:
		return val.String()
	default:
		return val
	}
}

// pgFloat keeps NaN and infinity, which JSON has no number for, as text.
func pgFloat(f float64) any {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return fmt.Sprint(f)
	}
	return f
}
