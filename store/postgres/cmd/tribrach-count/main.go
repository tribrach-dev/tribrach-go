// Command tribrach-count runs the read-only count and sample queries of
// Tribrach findings (tribrach.findings.v1) on one PostgreSQL database and
// writes its counts (tribrach.finding-counts.v1), then prints each
// finding's verdict there by core's rule.
//
//	tribrach-count -url postgres://... -findings findings.json -database staging [-out counts.json]
//
// It exits 1 when a finding is blocked on this database, 2 when it can't
// count.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/tribrach-dev/tribrach-go/findings"
	"github.com/tribrach-dev/tribrach-go/store/postgres"
)

func main() {
	url := flag.String("url", os.Getenv("DATABASE_URL"), "connection URL (default $DATABASE_URL)")
	path := flag.String("findings", "", "findings file (tribrach.findings.v1)")
	database := flag.String("database", "", "a label for the database, such as staging")
	out := flag.String("out", "", "write the counts here")
	flag.Parse()
	if *url == "" || *path == "" || *database == "" {
		flag.Usage()
		os.Exit(2)
	}
	f, err := findings.Read(*path)
	if err != nil {
		fail(err)
	}
	cs, err := postgres.Count(context.Background(), *url, *database, f)
	if err != nil {
		fail(err)
	}
	if *out != "" {
		b, _ := json.MarshalIndent(cs, "", "  ")
		if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
			fail(err)
		}
	}
	blocked := false
	for _, fd := range f.Findings {
		c := cs.Lookup(fd.ID)
		v := findings.Verdict(fd, c)
		blocked = blocked || v == "blocked"
		counted := "not counted"
		if c != nil {
			counted = fmt.Sprintf("%d of %d rows failing", c.Failing, c.Rows)
		}
		fmt.Printf("%-15s %s (%s)\n", v, fd.ID, counted)
	}
	if blocked {
		os.Exit(1)
	}
}

// fail reports findings that can't be counted (TRG0801).
func fail(err error) {
	fmt.Fprintf(os.Stderr, "TRG0801 Tribrach.Finding.Counts: the findings can't be counted: %v; fix: check -url, and that -findings is a tribrach.findings.v1 file with queries for this store\n", err)
	os.Exit(2)
}
