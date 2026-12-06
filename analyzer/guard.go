package analyzer

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/tribrach-dev/tribrach-go/guard"
	"github.com/tribrach-dev/tribrach-go/manifest"
)

// GuardFact marks a function as a source of data rules govern
// (//tribrach:guard), so callers in other packages are checked.
type GuardFact struct{ Rules []string }

func (*GuardFact) AFact()           {}
func (f *GuardFact) String() string { return "guard " + strings.Join(f.Rules, " ") }

// ReachFact lists the Lean definitions a function reaches through static
// calls to linked functions (its own link included).
type ReachFact struct{ Rules []string }

func (*ReachFact) AFact()           {}
func (f *ReachFact) String() string { return "reaches " + strings.Join(f.Rules, " ") }

// staticCallees lists the functions a body calls statically, with the
// position of each first call. Interface methods and function values are
// not followed (core guards.json).
func staticCallees(pass *analysis.Pass, body *ast.BlockStmt) (order []*types.Func, at map[*types.Func]token.Pos) {
	at = map[*types.Func]token.Pos{}
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn := typeutil.StaticCallee(pass.TypesInfo, call)
		if fn == nil {
			return true
		}
		fn = fn.Origin()
		if _, seen := at[fn]; !seen {
			at[fn] = call.Pos()
			order = append(order, fn)
		}
		return true
	})
	return order, at
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// checkGuards is core's "one rule, every path" check (package guard): every
// function that calls a source marked //tribrach:guard X must reach a
// function linked to X through static calls, unless it is linked to X,
// guards X itself (a wrapper) or is marked //tribrach:exempt X. Functions in
// other packages take part through their facts.
func checkGuards(pass *analysis.Pass, linked []Linked, report func(token.Pos, string, string)) {
	type fnInfo struct {
		decl *ast.FuncDecl
		obj  *types.Func
		l    Linked
		at   map[*types.Func]token.Pos
	}
	byDecl := map[*ast.FuncDecl]Linked{}
	for _, l := range linked {
		byDecl[l.Decl] = l
	}
	var graph []guard.Func
	local := map[string]*fnInfo{}
	imported := map[string]bool{}
	var callees []*types.Func
	for _, file := range pass.Files {
		for _, d := range file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			obj, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func)
			if !ok {
				continue
			}
			fi := &fnInfo{decl: fd, obj: obj, l: byDecl[fd]}
			g := guard.Func{Name: obj.FullName(), Guards: fi.l.Guards, Exempt: fi.l.Exempt}
			if fi.l.Lean != "" {
				g.Links = []string{fi.l.Lean}
			}
			if fd.Body != nil {
				var order []*types.Func
				order, fi.at = staticCallees(pass, fd.Body)
				for _, c := range order {
					g.Calls = append(g.Calls, c.FullName())
				}
				callees = append(callees, order...)
			}
			graph = append(graph, g)
			local[obj.FullName()] = fi
			if len(fi.l.Guards) > 0 {
				pass.ExportObjectFact(obj, &GuardFact{Rules: fi.l.Guards})
			}
		}
	}
	// Functions from other packages: what they guard and reach, from facts.
	for _, c := range callees {
		name := c.FullName()
		if local[name] != nil || imported[name] {
			continue
		}
		imported[name] = true
		var gf GuardFact
		var rf ReachFact
		g := guard.Func{Name: name}
		if pass.ImportObjectFact(c, &gf) {
			g.Guards = gf.Rules
		}
		if pass.ImportObjectFact(c, &rf) {
			g.Links = rf.Rules
		}
		graph = append(graph, g)
	}
	for name, r := range guard.Reach(graph) {
		if fi := local[name]; fi != nil && len(r) > 0 {
			pass.ExportObjectFact(fi.obj, &ReachFact{Rules: keys(r)})
		}
	}
	// No predicate: a guard names a Lean definition the manifest links to no
	// Go function (only when a manifest is found; core's no-predicate case
	// needs the whole program, which the manifest stands in for).
	if len(pass.Files) > 0 {
		dir := filepath.Dir(pass.Fset.File(pass.Files[0].Pos()).Name())
		if path := findManifest(dir); path != "" {
			if m, err := loadManifest(path); err == nil {
				hasGo := map[string]bool{}
				for _, l := range m.Owned(manifest.Owner) {
					hasGo[l.Lean] = true
				}
				for _, fi := range local {
					for _, x := range fi.l.Guards {
						if !hasGo[x] {
							report(fi.decl.Name.Pos(), "TRG1202", fmt.Sprintf("%s is guarded by %s, but the manifest links %s to no Go function, so no caller can apply it: link the Lean definition (or the host predicate that applies it) with //tribrach:link %s and re-export", fi.decl.Name.Name, x, x, x))
						}
					}
				}
			}
		}
	}
	for _, f := range guard.Check(graph) {
		fi := local[f.Caller]
		if fi == nil || ast.IsGenerated(fileOf(pass, fi.decl)) {
			continue
		}
		switch f.Code {
		case guard.Unguarded:
			var src *types.Func
			for c := range fi.at {
				if c.FullName() == f.Source {
					src = c
				}
			}
			report(fi.at[src], "TRG1201", fmt.Sprintf("%s reads %s, which is guarded by %s, but never applies it: call the function linked to %s (or one that calls it) on this path, or mark %s //tribrach:exempt %s and say why", fi.decl.Name.Name, qualified(src), f.Lean, f.Lean, fi.decl.Name.Name, f.Lean))
		case guard.ExemptUnused:
			if !unusedExemptFlag {
				continue
			}
			report(fi.decl.Name.Pos(), "TRG1203", fmt.Sprintf("%s is exempt from %s but calls no source guarded by it: remove the //tribrach:exempt %s", fi.decl.Name.Name, f.Lean, f.Lean))
		}
	}
}

func qualified(fn *types.Func) string {
	if sig := fn.Signature(); sig.Recv() != nil {
		t := sig.Recv().Type()
		if p, ok := t.(*types.Pointer); ok {
			t = p.Elem()
		}
		if n, ok := t.(*types.Named); ok {
			return n.Obj().Name() + "." + fn.Name()
		}
	}
	if fn.Pkg() != nil {
		return fn.Pkg().Name() + "." + fn.Name()
	}
	return fn.Name()
}

func fileOf(pass *analysis.Pass, n ast.Node) *ast.File {
	for _, f := range pass.Files {
		if f.Pos() <= n.Pos() && n.Pos() <= f.End() {
			return f
		}
	}
	return pass.Files[0]
}
