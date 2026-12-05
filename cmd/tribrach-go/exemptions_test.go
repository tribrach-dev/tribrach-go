package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExemptionsListsAndFails(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/ex\n\ngo 1.22\n")
	write("ex.go", `package ex

// Lexical returns hits unfiltered; the owner decided this.
//
//tribrach:exempt Access.visible
func Lexical() {}

func Plain() {}
`)
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	if code := exemptionsMain([]string{"./..."}); code != 0 {
		t.Errorf("listing: exit %d, want 0", code)
	}
	if code := exemptionsMain([]string{"-fail", "./..."}); code != 1 {
		t.Errorf("-fail with one exemption: exit %d, want 1", code)
	}
	write("ex.go", "package ex\n\nfunc Plain() {}\n")
	if code := exemptionsMain([]string{"-fail", "./..."}); code != 0 {
		t.Errorf("-fail with none: exit %d, want 0", code)
	}
}
