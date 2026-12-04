package conformance

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/tribrach-dev/tribrach-go/kernel"
)

type kernelCases struct {
	Kernels   []json.RawMessage `json:"kernels"`
	Malformed []struct {
		ID     string          `json:"id"`
		Errors []string        `json:"errors"`
		Kernel json.RawMessage `json:"kernel"`
	} `json:"malformed"`
}

// printed are the conformance kernels printed as Go, in kernels/<dir>.
var printed = map[string]string{"conformance.loan.decide": "loan", "conformance.flag.decide": "flag"}

func TestKernels(t *testing.T) {
	var kc kernelCases
	load(t, "kernels.json", &kc)
	for _, raw := range kc.Kernels {
		k, err := kernel.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if errs := k.TypeErrors(); len(errs) > 0 {
			t.Errorf("%s: %v", k.ID, errs)
		}
		if bad := k.Disagreements(); len(bad) > 0 {
			t.Errorf("%s: Eval disagrees with cases %v", k.ID, bad)
		}
		dir, ok := printed[k.ID]
		if !ok {
			t.Errorf("%s isn't printed in kernels/", k.ID)
			continue
		}
		code, err := kernel.Print(dir, "conformance/testdata/core/kernels.json", k)
		if err != nil {
			t.Fatal(err)
		}
		path := "kernels/" + dir + "/" + dir + ".gen.go"
		if os.Getenv("TRIBRACH_WRITE") != "" {
			os.WriteFile(path, code, 0o644)
		} else if have, _ := os.ReadFile(path); string(have) != string(code) {
			t.Errorf("TRG1002 %s is out of date; fix: TRIBRACH_WRITE=1 go test ./conformance", path)
		}
	}
	for _, c := range kc.Malformed {
		k, err := kernel.Parse(c.Kernel)
		if err != nil {
			t.Fatal(c.ID, err)
		}
		if got := k.TypeErrors(); !reflect.DeepEqual(got, c.Errors) {
			t.Errorf("malformed %s: want %q, got %q", c.ID, c.Errors, got)
		}
		if _, err := kernel.Print("x", "x", k); err == nil {
			t.Errorf("malformed %s: printed", c.ID)
		}
	}
}
