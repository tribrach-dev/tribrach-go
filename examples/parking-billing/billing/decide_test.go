package billing

import (
	"testing"

	"github.com/tribrach-dev/tribrach-go/kernel"
)

const kernelFile = "../core/kernels/billing.charge.decide.json"

// The printed decision gives the answer Lean's model gives in every case.
func TestDecideMatchesModel(t *testing.T) {
	kernel.Run(t, kernelFile, DecideVal)
}

// The expected failure: a bank that skips the lookup (always answers as if
// there were no earlier request) fails 61 of the 72 cases, as core's
// #guard says.
func TestSkippingTheLookupIsCaught(t *testing.T) {
	k, err := kernel.Read(kernelFile)
	if err != nil {
		t.Fatal(err)
	}
	skips := func(in map[string]kernel.Val) (kernel.Val, error) {
		in2 := map[string]kernel.Val{"bank": in["bank"], "earlier": kernel.NoneVal(), "request": in["request"]}
		return DecideVal(in2)
	}
	if bad := kernel.Check(k, skips); len(bad) != 61 {
		t.Errorf("a bank that skips the lookup fails %d cases, want 61", len(bad))
	}
}
