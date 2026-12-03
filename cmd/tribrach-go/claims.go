package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/tribrach-dev/tribrach-go/storefacets"
)

// claimsMain turns a migration linter's own report into evidence claims
// (tribrach.evidence.v1), using a facets file's mapping for that tool.
//
//	tribrach-go claims -facets facets.json -tool squawk -version 2.74.0 -report squawk.json [-o evidence.json] [-strict] files...
//
// files are the migrations the linter checked, as its report names them; a
// file with no finding gets tested claims. With -strict it exits 1 when a
// claim is refuted.
func claimsMain(args []string) int {
	fs := flag.NewFlagSet("claims", flag.ExitOnError)
	facetsPath := fs.String("facets", "", "store facets file (tribrach.store-facets.v1), such as tribrach-data's stores/postgres/facets.json")
	tool := fs.String("tool", "", "the linter, as the facets file names it")
	version := fs.String("version", "", "the linter's version, for the claims' scope")
	reportPath := fs.String("report", "", "the linter's JSON report")
	out := fs.String("o", "", "write the evidence report here (default: stdout)")
	title := fs.String("title", "", "the report's title (default: <tool> <version>)")
	strict := fs.Bool("strict", false, "exit 1 when a claim is refuted")
	findingsOut := fs.String("findings", "", "also write statement findings (tribrach.findings.v1) here")
	fs.Parse(args)
	if *facetsPath == "" || *tool == "" || *version == "" || *reportPath == "" {
		fs.Usage()
		return 2
	}
	diag := func(err error) int {
		fmt.Fprintf(os.Stderr, "TRG0701 Tribrach.StoreFacets.Linter.claims: %v; fix: check -facets, -tool and -report\n", err)
		return 2
	}
	f, err := storefacets.Read(*facetsPath)
	if err != nil {
		return diag(err)
	}
	l, ok := f.Linter(*tool)
	if !ok {
		return diag(fmt.Errorf("%s has no mapping for %s", *facetsPath, *tool))
	}
	data, err := os.ReadFile(*reportPath)
	if err != nil {
		return diag(err)
	}
	findings, err := l.ReadReport(data)
	if err != nil {
		return diag(err)
	}
	if *title == "" {
		*title = *tool + " " + *version
	}
	rep, unmapped := f.Claims(l, *version, *title, fs.Args(), findings)
	b, _ := json.MarshalIndent(rep, "", "  ")
	b = append(b, '\n')
	if *out == "" {
		os.Stdout.Write(b)
	} else if err := os.WriteFile(*out, b, 0o644); err != nil {
		return diag(err)
	}
	if *findingsOut != "" {
		fb, _ := json.MarshalIndent(f.StatementFindings(l, *version, findings), "", "  ")
		if err := os.WriteFile(*findingsOut, append(fb, '\n'), 0o644); err != nil {
			return diag(err)
		}
	}
	refuted := 0
	for _, s := range rep.Sections {
		for _, c := range s.Claims {
			if c.Level == "refuted" {
				refuted++
			}
		}
	}
	fmt.Fprintf(os.Stderr, "%s: %d findings, %d refuted claims, %d findings with rules the mapping doesn't cover\n",
		*title, len(findings), refuted, len(unmapped))
	if *strict && refuted > 0 {
		return 1
	}
	return 0
}
