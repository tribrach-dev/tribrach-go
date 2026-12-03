package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/tribrach-dev/tribrach-go/findings"
)

// TestCount needs a server: DATABASE_URL, such as a CI service container.
// It counts a neutral finding over a scratch table with one failing row.
func TestCount(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL is not set")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	for _, s := range []string{
		"DROP TABLE IF EXISTS tribrach_count_items",
		"CREATE TABLE tribrach_count_items (id text PRIMARY KEY, a bigint NOT NULL, b bigint)",
		"INSERT INTO tribrach_count_items VALUES ('r1', 10, 5), ('r2', 10, NULL), ('r3', 90, 10)",
	} {
		if _, err := conn.Exec(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	defer conn.Exec(ctx, "DROP TABLE tribrach_count_items")
	f, err := findings.Read("testdata/items.findings.json")
	if err != nil {
		t.Fatal(err)
	}
	cs, err := Count(ctx, url, "test", f)
	if err != nil {
		t.Fatal(err)
	}
	c := cs.Lookup("items.total")
	if c == nil || c.Rows != 3 || c.Failing != 2 || len(c.Sample) != 2 || string(c.Sample[0]) != `{"a":10,"b":null,"id":"r2"}` {
		t.Fatalf("counts: %+v", cs)
	}
	if v := findings.Verdict(f.Findings[0], c); v != "blocked" {
		t.Errorf("verdict %s", v)
	}
	if cs.Lookup("lock") != nil {
		t.Error("a finding without queries was counted")
	}
}
