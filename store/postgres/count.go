package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/tribrach-dev/tribrach-go/findings"
)

// Count runs each finding's read-only count and sample queries on the
// database at url, as they are written, and returns the counts
// (tribrach.finding-counts.v1) labelled database. Findings without queries
// are skipped. The queries run in one read-only transaction, so they see
// one snapshot and can't change anything.
func Count(ctx context.Context, url, database string, f findings.File) (findings.Counts, error) {
	out := findings.Counts{Format: findings.CountsFormat, Database: database, At: time.Now().UTC().Format(time.RFC3339), Counts: []findings.Count{}}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return out, err
	}
	defer conn.Close(ctx)
	var v string
	if err := conn.QueryRow(ctx, "SHOW server_version").Scan(&v); err != nil {
		return out, err
	}
	out.Server = "PostgreSQL " + v
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	for _, fd := range f.Findings {
		if fd.Queries == nil {
			continue
		}
		c := findings.Count{Finding: fd.ID, Sample: []json.RawMessage{}}
		if err := tx.QueryRow(ctx, fd.Queries.Count).Scan(&c.Rows, &c.Failing); err != nil {
			return out, fmt.Errorf("%s: count: %w", fd.ID, err)
		}
		rows, err := tx.Query(ctx, fd.Queries.Sample)
		if err != nil {
			return out, fmt.Errorf("%s: sample: %w", fd.ID, err)
		}
		fields := rows.FieldDescriptions()
		for rows.Next() {
			vals, err := rows.Values()
			if err != nil {
				rows.Close()
				return out, err
			}
			row := map[string]any{}
			for i, fl := range fields {
				row[fl.Name] = jsonValue(vals[i])
			}
			b, _ := json.Marshal(row)
			c.Sample = append(c.Sample, b)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return out, fmt.Errorf("%s: sample: %w", fd.ID, err)
		}
		out.Counts = append(out.Counts, c)
	}
	return out, nil
}
