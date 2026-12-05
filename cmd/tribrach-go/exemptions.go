package main

import (
	"flag"
	"fmt"
	"go/token"
	"os"

	"golang.org/x/tools/go/packages"

	"github.com/tribrach-dev/tribrach-go/analyzer"
)

// exemptionsMain lists every //tribrach:exempt in the packages, so a
// reviewer sees each path that deliberately skips a guarded rule (core
// tests/conformance/guards.json). With -fail it exits 1 when there are any.
func exemptionsMain(args []string) int {
	fs := flag.NewFlagSet("exemptions", flag.ExitOnError)
	fail := fs.Bool("fail", false, "exit 1 if any function is exempt")
	fs.Parse(args)
	patterns := fs.Args()
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	fset := token.NewFileSet()
	pkgs, err := packages.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax,
		Fset: fset,
	}, patterns...)
	if err != nil {
		fmt.Fprintln(os.Stderr, "tribrach-go:", err)
		return 2
	}
	n := 0
	for _, pkg := range pkgs {
		for _, f := range pkg.Syntax {
			for _, l := range analyzer.Collect(pkg.PkgPath, f, func(token.Pos, string, string) {}) {
				for _, x := range l.Exempt {
					pos := fset.Position(l.Decl.Name.Pos())
					fmt.Printf("%s:%d: %s is exempt from %s\n", pos.Filename, pos.Line, l.Symbol, x)
					n++
				}
			}
		}
	}
	if n == 0 {
		fmt.Println("no exemptions")
	}
	if *fail && n > 0 {
		return 1
	}
	return 0
}
