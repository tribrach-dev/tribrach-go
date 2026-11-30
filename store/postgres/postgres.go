// Package postgres runs Tribrach run plans (tribrach.store-plan.v1) on
// PostgreSQL with pgx. Each case runs in a scratch schema that is dropped
// afterwards, with one connection per session.
//
// It only translates: statements and parameters go to the server as the
// plan writes them, and errors come back as the SQLSTATE and constraint
// the server reports. What they mean is the plan's business.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/tribrach-dev/tribrach-go/storeplan"
)

// Store connects to one server.
type Store struct {
	URL     string
	Dialect storeplan.Dialect
	seq     atomic.Int64
	prefix  string
}

// New returns a store for a connection URL.
func New(url string, d storeplan.Dialect) *Store {
	return &Store{URL: url, Dialect: d, prefix: fmt.Sprintf("tribrach_%d", time.Now().UnixNano()%1_000_000_000)}
}

func (s *Store) Server(ctx context.Context) (string, error) {
	conn, err := pgx.Connect(ctx, s.URL)
	if err != nil {
		return "", err
	}
	defer conn.Close(ctx)
	var v string
	if err := conn.QueryRow(ctx, "SHOW server_version").Scan(&v); err != nil {
		return "", err
	}
	return "PostgreSQL " + strings.Fields(v)[0], nil
}

type caseStore struct {
	s      *Store
	schema string
	conns  map[string]*pgx.Conn
}

func (s *Store) NewCase(ctx context.Context, sessions []string, setup []string) (storeplan.CaseStore, error) {
	cs := &caseStore{s: s, schema: fmt.Sprintf("%s_%d", s.prefix, s.seq.Add(1)), conns: map[string]*pgx.Conn{}}
	for i, name := range sessions {
		conn, err := pgx.Connect(ctx, s.URL)
		if err != nil {
			cs.Close(ctx)
			return nil, err
		}
		cs.conns[name] = conn
		if i == 0 {
			if _, err := conn.Exec(ctx, "CREATE SCHEMA "+cs.schema); err != nil {
				cs.Close(ctx)
				return nil, err
			}
		}
		if _, err := conn.Exec(ctx, "SET search_path TO "+cs.schema); err != nil {
			cs.Close(ctx)
			return nil, err
		}
	}
	main := cs.conns[sessions[0]]
	for _, stmt := range setup {
		if _, err := main.Exec(ctx, stmt); err != nil {
			cs.Close(ctx)
			return nil, fmt.Errorf("%s: %w", stmt, err)
		}
	}
	return cs, nil
}

func (cs *caseStore) Close(ctx context.Context) error {
	var first *pgx.Conn
	for _, c := range cs.conns {
		if first == nil {
			first = c
			continue
		}
		c.Close(ctx)
	}
	if first == nil {
		return nil
	}
	_, err := first.Exec(ctx, "DROP SCHEMA IF EXISTS "+cs.schema+" CASCADE")
	first.Close(ctx)
	return err
}

// params decodes a step's parameters. A parameter the server describes as
// json or jsonb goes as its JSON text, so a JSON string stays a string.
func params(raw []json.RawMessage, oids []uint32) ([]any, error) {
	out := make([]any, len(raw))
	for i, r := range raw {
		if i < len(oids) && (oids[i] == pgtype.JSONBOID || oids[i] == pgtype.JSONOID) {
			if string(r) == "null" {
				out[i] = nil
			} else {
				out[i] = string(r)
			}
			continue
		}
		var v any
		dec := json.NewDecoder(strings.NewReader(string(r)))
		dec.UseNumber()
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		switch x := v.(type) {
		case json.Number:
			n, err := x.Int64()
			if err != nil {
				return nil, fmt.Errorf("parameter %d: %s is not a whole number", i+1, x)
			}
			out[i] = n
		default:
			out[i] = x
		}
	}
	return out, nil
}

var quoted = regexp.MustCompile(`"([^"]+)"`)

func (cs *caseStore) refusal(err error) storeplan.Observed {
	var pe *pgconn.PgError
	if !errors.As(err, &pe) {
		return storeplan.Failed(err.Error())
	}
	switch {
	case cs.s.Dialect.ReportsName(pe.Code):
		name := ""
		if m := quoted.FindStringSubmatch(pe.Message); m != nil {
			name = m[1]
		}
		return storeplan.Refused(pe.Code, name)
	case pe.Code == "23502":
		return storeplan.Refused(pe.Code, cs.s.Dialect.NotNullName(pe.TableName, pe.ColumnName))
	}
	return storeplan.Refused(pe.Code, pe.ConstraintName)
}

func (cs *caseStore) Exec(ctx context.Context, session, sql string, raw []json.RawMessage) storeplan.Observed {
	conn, ok := cs.conns[session]
	if !ok {
		return storeplan.Failed("no session " + session)
	}
	var oids []uint32
	if len(raw) > 0 {
		sd, err := conn.Prepare(ctx, "", sql)
		if err != nil {
			return cs.refusal(err)
		}
		oids = sd.ParamOIDs
	}
	args, err := params(raw, oids)
	if err != nil {
		return storeplan.Failed(err.Error())
	}
	rows, err := conn.Query(ctx, sql, args...)
	if err != nil {
		return cs.refusal(err)
	}
	defer rows.Close()
	fields := rows.FieldDescriptions()
	var out []json.RawMessage
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return storeplan.Failed(err.Error())
		}
		row := map[string]any{}
		for i, f := range fields {
			row[f.Name] = jsonValue(vals[i])
		}
		b, err := json.Marshal(row)
		if err != nil {
			return storeplan.Failed(err.Error())
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return cs.refusal(err)
	}
	if len(fields) == 0 {
		return storeplan.Ok()
	}
	return storeplan.Observed{Kind: "rows", Rows: out}
}

func (cs *caseStore) Probe(ctx context.Context, session, query string, raw []json.RawMessage) storeplan.Observed {
	o := cs.Exec(ctx, session, query, raw)
	if o.Kind != "rows" {
		return o
	}
	var first []any
	for _, r := range o.Rows {
		var m map[string]any
		_ = json.Unmarshal(r, &m)
		for _, v := range m {
			first = append(first, v)
			break
		}
	}
	if first == nil {
		first = []any{}
	}
	b, _ := json.Marshal(first)
	return storeplan.Observed{Kind: "value", Value: b}
}

// jsonValue turns what pgx decodes into the JSON value core compares.
func jsonValue(v any) any {
	switch x := v.(type) {
	case nil, bool, string, int64, int32, int16, float64, map[string]any, []any:
		return x
	case pgtype.Numeric:
		if x.Valid && x.Exp >= 0 {
			return new(big.Int).Mul(x.Int, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(x.Exp)), nil))
		}
		return fmt.Sprint(x)
	case []byte:
		return string(x)
	}
	return fmt.Sprint(v)
}
