package counter

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/tribrach-dev/tribrach-go/manifest"
	"github.com/tribrach-dev/tribrach-go/replay"
)

// harness drives a step function through the vectors.
type harness struct {
	max  uint
	n    uint
	step func(max uint, op Op, n uint) uint
}

func (h *harness) Start(s json.RawMessage) error { return json.Unmarshal(s, &h.n) }
func (h *harness) State() (any, error)           { return h.n, nil }
func (h *harness) Apply(op replay.Op) error {
	switch Op(op.Name) {
	case Incr, Reset:
		h.n = h.step(h.max, Op(op.Name), h.n)
		return nil
	}
	return fmt.Errorf("unknown operation %q", op.Name)
}

func TestStepMatchesModel(t *testing.T) {
	replay.Run(t, "testdata/counter.vectors.json", func() replay.Harness {
		return &harness{max: 3, step: Step}
	})
}

// The exhaustive vectors hold one case per valid state and operation (core
// proves they cover every state that keeps the counter's rule), so passing
// them means Step agrees with the model on its whole domain.
func TestStepMatchesModelOnEveryInput(t *testing.T) {
	replay.Run(t, "testdata/counter.all.vectors.json", func() replay.Harness {
		return &harness{max: 3, step: Step}
	})
}

// TestLiveOracle replays vectors the model generated for this run, from a
// new seed each time (TRIBRACH_ORACLE_VECTORS, set by CI). Without it the
// test is skipped.
func TestLiveOracle(t *testing.T) {
	path := os.Getenv("TRIBRACH_ORACLE_VECTORS")
	if path == "" {
		t.Skip("TRIBRACH_ORACLE_VECTORS is not set; CI sets it to vectors from `lake exe oracle --seed N`")
	}
	replay.Run(t, path, func() replay.Harness {
		return &harness{max: 3, step: Step}
	})
}

// The exhaustive vectors catch the off-by-one too, at the one input where
// it shows.
func TestEveryInputCatchesOffByOne(t *testing.T) {
	buggy := func(max uint, op Op, n uint) uint {
		if op == Incr && n <= max {
			return n + 1
		}
		return Step(max, op, n)
	}
	v, err := manifest.LoadVectors("testdata/counter.all.vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	failed := 0
	for _, r := range replay.Check(v, func() replay.Harness { return &harness{max: 3, step: buggy} }) {
		if r.Outcome != "ok" {
			failed++
		}
	}
	if failed != 1 {
		t.Errorf("want exactly one failing case (incr at max), got %d", failed)
	}
}

// The vectors must catch a plausible bug: allowing the counter to reach
// max + 1.
func TestVectorsCatchOffByOne(t *testing.T) {
	buggy := func(max uint, op Op, n uint) uint {
		if op == Incr && n <= max {
			return n + 1
		}
		return Step(max, op, n)
	}
	v, err := manifest.LoadVectors("testdata/counter.vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	failed := 0
	for _, r := range replay.Check(v, func() replay.Harness { return &harness{max: 3, step: buggy} }) {
		if r.Outcome != "ok" {
			failed++
			t.Log(r)
		}
	}
	if failed == 0 {
		t.Error("the vectors don't catch the off-by-one")
	}
}
