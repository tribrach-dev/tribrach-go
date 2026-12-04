package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/tribrach-dev/tribrach-go/kernel"
)

// kernelMain prints a kernel (tribrach.kernel.v1) as Go. With -n it writes
// nothing and exits 1 if the output file is out of date (TRG1002).
func kernelMain(args []string) int {
	fs := flag.NewFlagSet("kernel", flag.ExitOnError)
	pkg := fs.String("pkg", "", "Go package name for the printed file")
	out := fs.String("o", "", "output file")
	check := fs.Bool("n", false, "write nothing; exit 1 if the output file is out of date")
	fs.Parse(args)
	if *pkg == "" || *out == "" || fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: tribrach-go kernel -pkg name -o file.go [-n] kernel.json")
		return 2
	}
	path := fs.Arg(0)
	k, err := kernel.Read(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "TRG1001 tribrach-go kernel:", err)
		return 2
	}
	src := path
	if rel, err := filepath.Rel(filepath.Dir(*out), path); err == nil {
		src = filepath.ToSlash(rel)
	}
	code, err := kernel.Print(*pkg, src, k)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if *check {
		have, _ := os.ReadFile(*out)
		if !bytes.Equal(have, code) {
			fmt.Fprintf(os.Stderr, "TRG1002 %s is out of date with kernel %s (%s); fix: go generate, or run this command without -n\n", *out, k.ID, k.Lean)
			return 1
		}
		return 0
	}
	if err := os.WriteFile(*out, code, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "tribrach-go kernel:", err)
		return 2
	}
	return 0
}
