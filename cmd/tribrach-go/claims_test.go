package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestClaimsMatchDataExample runs the squawk step of tribrach-data's
// examples/linter-postgres and expects the evidence its Lean writes.
func TestClaimsMatchDataExample(t *testing.T) {
	dir := "testdata/linter-postgres"
	files, err := os.ReadFile(filepath.Join(dir, "files.txt"))
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "evidence.json")
	args := []string{"-facets", filepath.Join(dir, "facets.json"), "-tool", "squawk", "-version", "2.74.0",
		"-report", filepath.Join(dir, "squawk.json"), "-o", out,
		"-title", "squawk 2.74.0 on examples/linter-postgres"}
	args = append(args, strings.Fields(string(files))...)
	if code := claimsMain(args); code != 0 {
		t.Fatalf("exit %d", code)
	}
	var got, want any
	b, _ := os.ReadFile(out)
	_ = json.Unmarshal(b, &got)
	w, _ := os.ReadFile(filepath.Join(dir, "squawk.evidence.json"))
	_ = json.Unmarshal(w, &want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("evidence differs from tribrach-data's expected/squawk.evidence.json")
	}
	if code := claimsMain(append([]string{"-strict"}, args...)); code != 1 {
		t.Errorf("-strict with refuted claims: exit %d, want 1", code)
	}
}
