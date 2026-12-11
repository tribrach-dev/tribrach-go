package analyzer

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// ConstFact marks an exported package variable that its own package never
// writes and never lets escape, so reading it is reading a constant. A
// write from another package isn't seen (a known gap).
type ConstFact struct{}

func (*ConstFact) AFact()         {}
func (*ConstFact) String() string { return "const" }

// consts finds the package variables of the package being analyzed that
// act as constants: lookup tables, sentinel values, and function or
// interface variables set once (var timeNow = time.Now). A variable is a
// constant when no function writes it (assignment, ++, &x, a method with
// a pointer receiver) and, if its type shares memory (map, slice,
// pointer, chan), it is only indexed, ranged over or measured, never
// passed on. Exported variables of shared-memory types never count:
// any importer could change their contents.
type consts struct {
	init map[*types.Var]ast.Expr
	isC  map[*types.Var]bool
}

func newConsts(fset *token.FileSet, info *types.Info, files []*ast.File) *consts {
	c := &consts{init: map[*types.Var]ast.Expr{}, isC: map[*types.Var]bool{}}
	for _, f := range files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, s := range gd.Specs {
				vs := s.(*ast.ValueSpec)
				for i, name := range vs.Names {
					v, ok := info.Defs[name].(*types.Var)
					if !ok || name.Name == "_" {
						continue
					}
					c.isC[v] = !shares(v.Type()) || !v.Exported()
					if len(vs.Values) == len(vs.Names) {
						c.init[v] = vs.Values[i]
					} else if len(vs.Values) == 1 {
						c.init[v] = vs.Values[0]
					}
				}
			}
		}
	}
	// Every use decides (declarations are Defs, not Uses). Writes in
	// _test.go files don't count: tests swap a clock or a reader in, and
	// the code under test still runs with what the package set.
	for _, f := range files {
		if strings.HasSuffix(fset.File(f.Pos()).Name(), "_test.go") {
			continue
		}
		c.scan(info, f)
	}
	return c
}

// shares reports whether copying a value of t still shares memory.
func shares(t types.Type) bool {
	switch t.Underlying().(type) {
	case *types.Map, *types.Slice, *types.Pointer, *types.Chan:
		return true
	}
	return false
}

func (c *consts) scan(info *types.Info, body ast.Node) {
	var stack []ast.Node
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, n)
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		v, ok := info.Uses[id].(*types.Var)
		if !ok || !c.isC[v] {
			return true
		}
		if !c.readOnly(info, v, stack) {
			c.isC[v] = false
		}
		return true
	})
}

// readOnly judges one use of v; stack ends with the identifier.
func (c *consts) readOnly(info *types.Info, v *types.Var, stack []ast.Node) bool {
	var child ast.Node = stack[len(stack)-1]
	if sel, ok := stack[len(stack)-2].(*ast.SelectorExpr); ok && sel.Sel == child {
		child = sel // pkg.v
	}
	share := shares(v.Type())
	for i := len(stack) - 2; i >= 0; i-- {
		parent := stack[i]
		if parent == child {
			continue
		}
		switch p := parent.(type) {
		case *ast.ParenExpr:
			child = p
			continue
		case *ast.AssignStmt:
			for _, l := range p.Lhs {
				if l == child {
					return false
				}
			}
			return !share
		case *ast.IncDecStmt:
			return false
		case *ast.UnaryExpr:
			return p.Op != token.AND
		case *ast.RangeStmt:
			return p.X == child
		case *ast.IndexExpr:
			if p.X != child {
				return true // v is the index
			}
			if _, isArr := v.Type().Underlying().(*types.Array); isArr || share || isMap(info, p.X) {
				child = p // x[i]: judge how the element is used
				share = shares(info.TypeOf(p))
				continue
			}
			return true
		case *ast.SliceExpr:
			return false // x[:] aliases the array or slice
		case *ast.SelectorExpr:
			// x.f or x.Method
			if s, ok := info.Selections[p]; ok && s.Kind() == types.MethodVal {
				if sig, ok := s.Obj().Type().(*types.Signature); ok && sig.Recv() != nil {
					if _, ptr := sig.Recv().Type().(*types.Pointer); ptr && !shares(info.TypeOf(p.X)) {
						return false // implicit &x
					}
				}
				return !share
			}
			child = p
			share = shares(info.TypeOf(p))
			continue
		case *ast.CallExpr:
			if p.Fun == child {
				return true // calling a function variable
			}
			if b, ok := info.Uses[calleeIdent(p.Fun)].(*types.Builtin); ok && (b.Name() == "len" || b.Name() == "cap") {
				return true
			}
			return !share
		case *ast.CompositeLit, *ast.ReturnStmt, *ast.SendStmt, *ast.ValueSpec, *ast.KeyValueExpr:
			return !share
		case *ast.BinaryExpr, *ast.IfStmt, *ast.SwitchStmt, *ast.CaseClause, *ast.ExprStmt:
			return true
		default:
			return !share
		}
	}
	return true
}

func isMap(info *types.Info, x ast.Expr) bool {
	_, ok := info.TypeOf(x).Underlying().(*types.Map)
	return ok
}

func calleeIdent(fun ast.Expr) *ast.Ident {
	switch f := ast.Unparen(fun).(type) {
	case *ast.Ident:
		return f
	case *ast.SelectorExpr:
		return f.Sel
	}
	return nil
}
