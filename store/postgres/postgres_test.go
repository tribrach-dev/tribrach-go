package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/tribrach-dev/tribrach-go/storeplan"
)

// dialect holds what the runner reads from tribrach-data's PostgreSQL
// dialect: not-null naming, the codes that name rather than look up, and
// the lock probe.
func dialect() storeplan.Dialect {
	var d storeplan.Dialect
	d.Format, d.Store, d.ID = "tribrach.store-dialect.v1", "postgres", "postgres.v1"
	d.Naming.NotNull = "{table}.{column}"
	no := false
	d.Errors = []storeplan.ErrorMap{{Code: "42703", Reason: "unknown-column", Lookup: &no}}
	d.Probes = map[string]string{
		"locks": "SELECT mode FROM pg_locks WHERE locktype = 'relation' AND relation = $1::regclass AND granted ORDER BY mode",
	}
	return d
}

// TestSessions needs a server: DATABASE_URL, such as a CI service
// container.
func TestSessions(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL is not set")
	}
	p, err := storeplan.ReadPlan("testdata/sessions.plan.json")
	if err != nil {
		t.Fatal(err)
	}
	d := dialect()
	run, err := storeplan.Execute(context.Background(), p, d, New(url, d), storeplan.Options{})
	if err != nil {
		t.Fatal(err)
	}
	claim, err := storeplan.Evidence(p, run)
	if err != nil {
		t.Fatal(err)
	}
	if claim.Level != "tested" {
		t.Fatalf("%s: %v", claim.Level, claim.Trace)
	}
}
