package loan

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/tribrach-dev/tribrach-go/kernel"
)

// The printed code gives every case's output.
func TestReplay(t *testing.T) {
	data, err := os.ReadFile("../../testdata/core/kernels.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct{ Kernels []json.RawMessage }
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	for _, raw := range f.Kernels {
		k, err := kernel.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if k.ID == "conformance.loan.decide" {
			for _, msg := range kernel.Check(k, DecideVal) {
				t.Error(msg)
			}
			return
		}
	}
	t.Fatal("no conformance.loan.decide in kernels.json")
}
