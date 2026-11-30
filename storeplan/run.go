package storeplan

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// Store is what a driver gives the runner: a fresh, empty place for each
// case (a scratch schema or database), with the plan's setup already run.
type Store interface {
	// Server names the store and version, such as "PostgreSQL 16.4".
	Server(ctx context.Context) (string, error)
	// NewCase makes an empty place, opens one connection per session there
	// and runs setup on the first.
	NewCase(ctx context.Context, sessions []string, setup []string) (CaseStore, error)
}

// CaseStore is one case's sessions.
type CaseStore interface {
	// Exec runs a statement on a session: ok, rows for a query, refused
	// for an error the store reports, failed for anything else. It must
	// return when ctx is done.
	Exec(ctx context.Context, session, sql string, params []json.RawMessage) Observed
	// Probe runs a dialect probe query; the value is its first column.
	Probe(ctx context.Context, session, query string, args []json.RawMessage) Observed
	Close(ctx context.Context) error
}

// Options tune a run.
type Options struct {
	// StepTimeout bounds a statement that isn't expected to block.
	StepTimeout time.Duration
}

type pending struct {
	done chan Observed
}

// Execute runs every case of a plan and writes what it saw, stopping each
// case at the first observation that disagrees with the plan.
func Execute(ctx context.Context, p Plan, d Dialect, s Store, opt Options) (Run, error) {
	if opt.StepTimeout == 0 {
		opt.StepTimeout = 30 * time.Second
	}
	if d.ID != "" && d.ID != p.Dialect {
		return Run{}, fmt.Errorf("plan is for dialect %s, not %s", p.Dialect, d.ID)
	}
	server, err := s.Server(ctx)
	if err != nil {
		return Run{}, err
	}
	run := Run{Format: "tribrach.store-run.v1", Server: server}
	for _, c := range p.Cases {
		obs, err := runCase(ctx, p, d, s, c, opt)
		if err != nil {
			return Run{}, fmt.Errorf("case %s: %w", c.ID, err)
		}
		run.Cases = append(run.Cases, RunCase{ID: c.ID, Observed: obs})
	}
	return run, nil
}

func runCase(ctx context.Context, p Plan, d Dialect, s Store, c Case, opt Options) ([]Observed, error) {
	sessions := c.Sessions
	if len(sessions) == 0 {
		sessions = []string{"main"}
	}
	cs, err := s.NewCase(ctx, sessions, p.Setup)
	if err != nil {
		return []Observed{Failed("setup: " + err.Error())}, nil
	}
	defer cs.Close(context.WithoutCancel(ctx))
	caseCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	waiting := map[string]*pending{}
	var out []Observed
	for i, st := range c.Steps {
		e, err := ParseExpect(st.Expect)
		if err != nil {
			return nil, fmt.Errorf("step %d: %w", i+1, err)
		}
		session := st.Session
		if session == "" {
			session = "main"
		}
		var o Observed
		switch {
		case st.Await:
			w, ok := waiting[session]
			if !ok {
				return nil, fmt.Errorf("step %d: session %s has nothing to await", i+1, session)
			}
			delete(waiting, session)
			select {
			case o = <-w.done:
			case <-time.After(opt.StepTimeout):
				o = Failed("timed out waiting")
			}
		default:
			if _, busy := waiting[session]; busy {
				return nil, fmt.Errorf("step %d: session %s is still blocked", i+1, session)
			}
			w := &pending{done: make(chan Observed, 1)}
			go func() { w.done <- act(caseCtx, d, cs, session, st) }()
			wait := opt.StepTimeout
			if e.BlocksMs > 0 {
				wait = time.Duration(e.BlocksMs) * time.Millisecond
			}
			select {
			case o = <-w.done:
			case <-time.After(wait):
				if e.BlocksMs > 0 {
					o = Blocked()
					waiting[session] = w
				} else {
					o = Failed("timed out")
				}
			}
		}
		out = append(out, o)
		if o.Kind == "failed" || !Agrees(e, o) {
			break
		}
	}
	return out, nil
}

func act(ctx context.Context, d Dialect, cs CaseStore, session string, st Step) Observed {
	switch {
	case st.SQL != nil:
		return cs.Exec(ctx, session, *st.SQL, st.Params)
	case st.Begin:
		return cs.Exec(ctx, session, "BEGIN", nil)
	case st.Commit:
		return cs.Exec(ctx, session, "COMMIT", nil)
	case st.Rollback:
		return cs.Exec(ctx, session, "ROLLBACK", nil)
	case st.Probe != "":
		q, ok := d.Probes[st.Probe]
		if !ok {
			return Failed("dialect has no probe " + st.Probe)
		}
		return cs.Probe(ctx, session, q, st.Args)
	}
	return Failed("step has no action")
}
