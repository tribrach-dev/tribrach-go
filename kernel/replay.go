package kernel

import (
	"fmt"
	"testing"
)

// Decide runs printed code on one case's inputs (the <Func>Val that Print
// writes).
type Decide func(map[string]Val) (Val, error)

// Check runs every case through decide and describes each disagreement
// (TRG1003), so a test can also check that a wrong decision is caught.
func Check(k *Kernel, decide Decide) []string {
	var bad []string
	for i, c := range k.Cases {
		in := map[string]Val{}
		for _, x := range c.Inputs {
			in[x.Name] = x.Val
		}
		got, err := decide(in)
		switch {
		case err != nil:
			bad = append(bad, fmt.Sprintf("TRG1003 %s case %d: %v", k.ID, i, err))
		case !Equal(got, c.Output):
			bad = append(bad, fmt.Sprintf("TRG1003 %s case %d: %s (%s) gives %s, the code gives %s; fix: print the kernel again (tribrach-go kernel), never edit printed code",
				k.ID, i, k.Lean, inputsString(c.Inputs), c.Output, got))
		}
	}
	return bad
}

func inputsString(in []Input) string {
	s := ""
	for i, x := range in {
		if i > 0 {
			s += ", "
		}
		s += x.Name + " = " + x.Val.String()
	}
	return s
}

// Run replays the kernel file's cases against decide, failing t once per
// disagreement.
func Run(t testing.TB, path string, decide Decide) {
	t.Helper()
	k, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, msg := range Check(k, decide) {
		t.Error(msg)
	}
}
