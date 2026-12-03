package findings

import "testing"

func TestVerdict(t *testing.T) {
	rows := Finding{ID: "f", Kind: "rows", Level: "proved", Without: "refuted",
		Assumptions: []Assumption{{ID: "a", State: "unconfirmed"}}}
	cases := []struct {
		state string
		count *Count
		want  string
	}{
		{"unconfirmed", nil, "needs-decision"},
		{"confirmed", nil, "safe"},
		{"rejected", nil, "unknown"},
		{"rejected", &Count{Rows: 10}, "needs-decision"},
		{"confirmed", &Count{Rows: 10, Failing: 1}, "blocked"},
	}
	for _, c := range cases {
		f := rows
		f.Assumptions = []Assumption{{ID: "a", State: c.state}}
		if got := Verdict(f, c.count); got != c.want {
			t.Errorf("%s, %+v: got %s, want %s", c.state, c.count, got, c.want)
		}
	}
	st := Finding{Kind: "statement", Level: "refuted", Without: "unknown"}
	if got := Verdict(st, nil); got != "needs-decision" {
		t.Errorf("statement: got %s", got)
	}
}
