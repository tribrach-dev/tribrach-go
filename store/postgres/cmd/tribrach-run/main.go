// Command tribrach-run runs a Tribrach run plan on PostgreSQL and writes
// the run (tribrach.store-run.v1).
//
//	tribrach-run -url postgres://... -dialect dialect.json -plan plan.json [-out run.json]
//
// It exits 1 when the run refutes the plan's claim, 2 when it can't say,
// and prints each case that didn't agree.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/tribrach-dev/tribrach-go/store/postgres"
	"github.com/tribrach-dev/tribrach-go/storeplan"
)

func main() {
	url := flag.String("url", os.Getenv("DATABASE_URL"), "connection URL (default $DATABASE_URL)")
	dialectPath := flag.String("dialect", "", "store dialect file (tribrach.store-dialect.v1)")
	planPath := flag.String("plan", "", "run plan file (tribrach.store-plan.v1)")
	out := flag.String("out", "", "write the run here")
	flag.Parse()
	if *url == "" || *dialectPath == "" || *planPath == "" {
		flag.Usage()
		os.Exit(2)
	}
	d, err := storeplan.ReadDialect(*dialectPath)
	if err != nil {
		fail(err)
	}
	p, err := storeplan.ReadPlan(*planPath)
	if err != nil {
		fail(err)
	}
	ctx := context.Background()
	run, err := storeplan.Execute(ctx, p, d, postgres.New(*url, d), storeplan.Options{})
	if err != nil {
		fail(err)
	}
	if *out != "" {
		b, _ := json.MarshalIndent(run, "", "  ")
		if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
			fail(err)
		}
	}
	claim, err := storeplan.Evidence(p, run)
	if err != nil {
		fail(err)
	}
	fmt.Printf("%s: %s (%s)\n", claim.Level, claim.Statement, claim.Scope)
	for _, t := range claim.Trace {
		fmt.Println("  " + t)
	}
	switch claim.Level {
	case "refuted":
		os.Exit(1)
	case "unknown":
		os.Exit(2)
	}
}

// fail reports a plan that can't be run at all (TRG0601).
func fail(err error) {
	fmt.Fprintf(os.Stderr, "TRG0601 Tribrach.StorePlan.Plan: the plan can't be run: %v; fix: check -url, and that -dialect and -plan are the files tribrach-data's `lake exe stores` writes\n", err)
	os.Exit(2)
}
