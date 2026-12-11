package analyzer

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/token"
	"go/types"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// EffectFact records that a function outside the standard library reaches
// an effect the model doesn't have (the first one found, in source order),
// so pure code in other packages can't call it unnoticed. The standard
// library is judged by classifyCall's list instead.
type EffectFact struct {
	Code string // TRG0301..TRG0305
	What string // e.g. "time.Now", or "time.Now (through example.com/x.F)"
}

func (*EffectFact) AFact()           {}
func (f *EffectFact) String() string { return "effect " + f.Code + " " + f.What }

// PureFact marks a function that is //tribrach:pure or linked, so call
// sites in other packages check the values passed to it.
type PureFact struct{}

func (*PureFact) AFact()         {}
func (*PureFact) String() string { return "pure" }

var stdCache sync.Map // path -> bool

// isStd reports whether a package path is in the standard library (found
// in GOROOT). Module paths without a dot, like "myapp/billing", are not.
func isStd(path string) bool {
	if v, ok := stdCache.Load(path); ok {
		return v.(bool)
	}
	p, err := build.Default.Import(path, "", build.FindOnly)
	std := err == nil && p.Goroot
	stdCache.Store(path, std)
	return std
}

type effect struct{ code, what string }

// effects infers, for every function declared in the package, the first
// effect it reaches through its body, function literals in it, and the
// functions it calls statically. Reading a package variable isn't an
// effect here (tables are read-only by convention); writing one is.
type effects struct {
	pass  *analysis.Pass
	decls map[*types.Func]*ast.FuncDecl
	memo  map[*types.Func]*effect // nil value: pure
	busy  map[*types.Func]bool
	c     *consts
	vmemo map[*types.Var]*effect
	vbusy map[*types.Var]bool
}

func newEffects(pass *analysis.Pass) *effects {
	e := &effects{pass: pass, decls: map[*types.Func]*ast.FuncDecl{},
		memo: map[*types.Func]*effect{}, busy: map[*types.Func]bool{},
		c: newConsts(pass.Fset, pass.TypesInfo, pass.Files), vmemo: map[*types.Var]*effect{}, vbusy: map[*types.Var]bool{}}
	for _, f := range pass.Files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				if obj, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func); ok {
					e.decls[obj] = fd
				}
			}
		}
	}
	return e
}

// of returns the first effect fn reaches, or nil.
func (e *effects) of(fn *types.Func) *effect {
	fn = fn.Origin()
	if fn.Pkg() == nil {
		return nil
	}
	if code := classifyCall(fn); code != "" {
		return &effect{code, funcName(fn)}
	}
	if fn.Pkg() != e.pass.Pkg {
		if isStd(fn.Pkg().Path()) {
			return nil
		}
		var f EffectFact
		if e.pass.ImportObjectFact(fn, &f) {
			return &effect{f.Code, f.What}
		}
		return nil
	}
	if r, ok := e.memo[fn]; ok {
		return r
	}
	if e.busy[fn] { // recursion: the cycle adds nothing new
		return nil
	}
	fd := e.decls[fn]
	if fd == nil {
		return nil
	}
	e.busy[fn] = true
	r := e.body(fd.Body)
	delete(e.busy, fn)
	e.memo[fn] = r
	return r
}

// body returns the first effect a block reaches.
func (e *effects) body(body ast.Node) *effect {
	var found *effect
	info := e.pass.TypesInfo
	ast.Inspect(body, func(n ast.Node) bool {
		if found != nil {
			return false
		}
		switch x := n.(type) {
		case *ast.CallExpr:
			if fn, ok := typeutil.Callee(info, x).(*types.Func); ok {
				if r := e.of(fn); r != nil {
					found = e.through(r, fn)
				}
			}
		case *ast.Ident:
			// A function used as a value (f := time.Now) counts as used.
			if fn, ok := info.Uses[x].(*types.Func); ok {
				if r := e.of(fn); r != nil {
					found = e.through(r, fn)
				}
			}
			// So does a constant variable holding one (var now = time.Now).
			if v, ok := info.Uses[x].(*types.Var); ok && isPackageVar(v) {
				found = e.ofVar(v)
			}
		case *ast.GoStmt:
			found = &effect{"TRG0305", "a goroutine"}
		case *ast.SendStmt:
			found = &effect{"TRG0305", "a channel send"}
		case *ast.SelectStmt:
			found = &effect{"TRG0305", "select"}
		case *ast.UnaryExpr:
			if x.Op == token.ARROW {
				found = &effect{"TRG0305", "a channel receive"}
			} else if x.Op == token.AND {
				if v := packageVar(info, x.X); v != nil {
					found = &effect{"TRG0304", "the package variable " + v.Pkg().Path() + "." + v.Name()}
				}
			}
		case *ast.AssignStmt:
			for _, lhs := range x.Lhs {
				if v := packageVar(info, lhs); v != nil {
					found = &effect{"TRG0304", "the package variable " + v.Pkg().Path() + "." + v.Name()}
				}
			}
		case *ast.IncDecStmt:
			if v := packageVar(info, x.X); v != nil {
				found = &effect{"TRG0304", "the package variable " + v.Pkg().Path() + "." + v.Name()}
			}
		}
		return found == nil
	})
	return found
}

// through names the function an effect was reached through, once.
func (e *effects) through(r *effect, fn *types.Func) *effect {
	if classifyCall(fn) != "" || strings.Contains(r.what, " (through ") {
		return r
	}
	return &effect{r.code, fmt.Sprintf("%s (through %s)", r.what, funcName(fn.Origin()))}
}

// packageVar returns the package-level variable an expression names
// (x, pkg.x, x.field, x[i]), or nil.
func packageVar(info *types.Info, x ast.Expr) *types.Var {
	for {
		switch y := x.(type) {
		case *ast.ParenExpr:
			x = y.X
			continue
		case *ast.SelectorExpr:
			if v, ok := info.Uses[y.Sel].(*types.Var); ok && !v.IsField() {
				x = y.Sel
				continue
			}
			x = y.X
			continue
		case *ast.IndexExpr:
			x = y.X
			continue
		case *ast.Ident:
			if v, ok := info.Uses[y].(*types.Var); ok && v.Pkg() != nil && !v.IsField() && v.Parent() == v.Pkg().Scope() {
				return v
			}
		}
		return nil
	}
}

// exportEffects records facts other packages need. EffectFact goes on
// unmarked functions that reach an effect (a function marked pure is checked
// in its own package and trusted elsewhere); PureFact goes on pure functions
// that take an interface or function, so their call sites can be checked.
func exportEffects(pass *analysis.Pass, e *effects, pure map[*types.Func]bool) {
	std := isStd(pass.Pkg.Path())
	for v, ok := range e.c.isC {
		if !v.Exported() {
			continue
		}
		if ok {
			pass.ExportObjectFact(v, &ConstFact{})
		}
		if r := e.ofVar(v); r != nil && !std {
			pass.ExportObjectFact(v, &EffectFact{Code: r.code, What: r.what})
		}
	}
	if std || strings.HasSuffix(pass.Pkg.Path(), ".test") {
		return // the standard library, or a generated test main
	}
	for fn := range e.decls {
		if strings.HasSuffix(pass.Fset.File(fn.Pos()).Name(), "_test.go") {
			continue // nothing outside the test binary calls test code
		}
		if pure[fn] {
			if takesValues(fn) {
				pass.ExportObjectFact(fn, &PureFact{})
			}
			continue
		}
		if r := e.of(fn); r != nil {
			pass.ExportObjectFact(fn, &EffectFact{Code: r.code, What: r.what})
		}
	}
}

// takesValues reports whether fn has an interface or function parameter.
func takesValues(fn *types.Func) bool {
	params := fn.Type().(*types.Signature).Params()
	for i := 0; i < params.Len(); i++ {
		switch u := params.At(i).Type().Underlying().(type) {
		case *types.Signature:
			return true
		case *types.Interface:
			if u.NumMethods() > 0 {
				return true
			}
		}
	}
	return false
}

// isPure reports whether fn is marked pure here or in its own package.
func isPure(pass *analysis.Pass, fn *types.Func, pure map[*types.Func]bool) bool {
	fn = fn.Origin()
	if fn.Pkg() == pass.Pkg {
		return pure[fn]
	}
	var f PureFact
	return pass.ImportObjectFact(fn, &f)
}

// checkCallSites is the other half of trusting interface and function
// parameters inside pure code: wherever a pure function is called, each
// value passed for such a parameter must be pure too. A value whose
// concrete type or function isn't known here (an interface value, a
// parameter) is trusted.
func checkCallSites(pass *analysis.Pass, e *effects, pure map[*types.Func]bool, allow map[string]bool,
	report func(token.Pos, string, string)) {
	info := pass.TypesInfo
	for _, f := range pass.Files {
		for _, d := range f.Decls {
			inPure := false
			if fd, ok := d.(*ast.FuncDecl); ok {
				if obj, ok := info.Defs[fd.Name].(*types.Func); ok {
					inPure = pure[obj]
				}
			}
			ast.Inspect(d, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				callee, ok := typeutil.Callee(info, call).(*types.Func)
				if !ok || !isPure(pass, callee, pure) {
					return true
				}
				sig := callee.Type().(*types.Signature)
				params := sig.Params()
				for i, arg := range call.Args {
					if i >= params.Len() || (sig.Variadic() && i >= params.Len()-1) {
						break
					}
					var r *effect
					var what string
					switch u := params.At(i).Type().Underlying().(type) {
					case *types.Signature:
						if inPure {
							continue // the caller's own purity check covers what it passes
						}
						r, what = funcArgEffect(info, e, arg)
					case *types.Interface:
						if u.NumMethods() == 0 {
							continue
						}
						r, what = ifaceArgEffect(pass, e, arg, u)
					}
					if r == nil || allow[r.code] || allow[r.what] {
						continue
					}
					msg := fmt.Sprintf("%s is pure, but is passed %s, which uses %s", callee.Name(), what, r.what)
					if r.what == what {
						msg = fmt.Sprintf("%s is pure, but is passed %s", callee.Name(), what)
					}
					report(arg.Pos(), r.code, msg+"; "+reasons[r.code]+", or pass a pure one")
				}
				return true
			})
		}
	}
}

func funcArgEffect(info *types.Info, e *effects, arg ast.Expr) (*effect, string) {
	switch a := ast.Unparen(arg).(type) {
	case *ast.FuncLit:
		return e.body(a.Body), "a function literal"
	case *ast.Ident, *ast.SelectorExpr:
		id, ok := a.(*ast.Ident)
		if !ok {
			id = a.(*ast.SelectorExpr).Sel
		}
		if fn, ok := info.Uses[id].(*types.Func); ok {
			return e.of(fn), funcName(fn.Origin())
		}
		if v, ok := info.Uses[id].(*types.Var); ok && isPackageVar(v) {
			return e.ofVar(v), varName(v)
		}
	}
	return nil, ""
}

func ifaceArgEffect(pass *analysis.Pass, e *effects, arg ast.Expr, iface *types.Interface) (*effect, string) {
	t := pass.TypesInfo.TypeOf(arg)
	if id := calleeIdent(arg); id != nil {
		if v, ok := pass.TypesInfo.Uses[id].(*types.Var); ok && isPackageVar(v) && types.IsInterface(t) {
			return e.ofVar(v), varName(v) // var rander = rand.Reader
		}
	}
	if t == nil || types.IsInterface(t) {
		return nil, ""
	}
	for i := 0; i < iface.NumMethods(); i++ {
		m := iface.Method(i)
		obj, _, _ := types.LookupFieldOrMethod(t, true, m.Pkg(), m.Name())
		if fn, ok := obj.(*types.Func); ok {
			if r := e.of(fn); r != nil {
				return r, fmt.Sprintf("%s (its %s method)", types.TypeString(t, types.RelativeTo(pass.Pkg)), m.Name())
			}
		}
	}
	return nil, ""
}

func isPackageVar(v *types.Var) bool {
	return v.Pkg() != nil && !v.IsField() && v.Parent() == v.Pkg().Scope()
}

func varName(v *types.Var) string { return v.Pkg().Path() + "." + v.Name() }

// classifyVar names the effect of reading a standard library variable
// that is a source of randomness (crypto/rand.Reader).
func classifyVar(v *types.Var) string {
	switch v.Pkg().Path() {
	case "math/rand", "math/rand/v2", "crypto/rand":
		return "TRG0302"
	}
	return ""
}

// isConst reports whether a package variable acts as a constant (see
// consts): judged here for this package, by ConstFact for others.
func (e *effects) isConst(v *types.Var) bool {
	if v.Pkg() == e.pass.Pkg {
		return e.c.isC[v]
	}
	var f ConstFact
	return e.pass.ImportObjectFact(v, &f)
}

// ofVar returns the effect of reading a package variable: a randomness
// source, or a variable whose initial value reaches an effect
// (var timeNow = time.Now). If the package also writes the variable,
// checkPurity reports that as shared state besides.
func (e *effects) ofVar(v *types.Var) *effect {
	if code := classifyVar(v); code != "" {
		return &effect{code, varName(v)}
	}
	if v.Pkg() != e.pass.Pkg {
		if isStd(v.Pkg().Path()) {
			return nil
		}
		var f EffectFact
		if e.pass.ImportObjectFact(v, &f) {
			return &effect{f.Code, f.What}
		}
		return nil
	}
	if e.c.init[v] == nil {
		return nil
	}
	if r, ok := e.vmemo[v]; ok {
		return r
	}
	if e.vbusy[v] {
		return nil
	}
	e.vbusy[v] = true
	r := e.body(e.c.init[v])
	delete(e.vbusy, v)
	if r != nil && !strings.Contains(r.what, " (through ") {
		r = &effect{r.code, r.what + " (through " + varName(v) + ")"}
	}
	e.vmemo[v] = r
	return r
}
