package analyzer

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// StepFact marks a function as one step of a kernel's shell
// (//tribrach:step), so callers in other packages see it.
type StepFact struct{ Kind string }

func (*StepFact) AFact()           {}
func (f *StepFact) String() string { return "step " + f.Kind }

// kernelShell is what a printed kernel (tribrach-go kernel) says about its
// shell: <Func>Shell and <Func>ShellCheckedBy.
type kernelShell struct {
	fn        *types.Func
	order     []string
	checkedBy string
}

func printedKernel(fn *types.Func) (kernelShell, bool) {
	if fn.Pkg() == nil || fn.Signature().Recv() != nil {
		return kernelShell{}, false
	}
	c, ok := fn.Pkg().Scope().Lookup(fn.Name() + "Shell").(*types.Const)
	if !ok || c.Val().Kind() != constant.String {
		return kernelShell{}, false
	}
	ks := kernelShell{fn: fn, order: strings.Fields(constant.StringVal(c.Val()))}
	if by, ok := fn.Pkg().Scope().Lookup(fn.Name() + "ShellCheckedBy").(*types.Const); ok && by.Val().Kind() == constant.String {
		ks.checkedBy = constant.StringVal(by.Val())
	}
	return ks, true
}

type event struct {
	kind     string
	pos      token.Pos
	deferred bool
}

// checkShells checks every function that calls a printed kernel: the steps
// around the call (functions marked //tribrach:step, and calling what a lock
// step returned as unlock) come in the order core exported. It reads the
// order of first calls in the source, not every path through the function.
func checkShells(pass *analysis.Pass, linked []Linked, report func(token.Pos, string, string)) {
	for _, l := range linked {
		if l.Step == "" {
			continue
		}
		if obj, ok := pass.TypesInfo.Defs[l.Decl.Name].(*types.Func); ok {
			pass.ExportObjectFact(obj, &StepFact{Kind: l.Step})
		}
	}
	stepOf := func(fn *types.Func) string {
		var f StepFact
		if pass.ImportObjectFact(fn, &f) {
			return f.Kind
		}
		return ""
	}
	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}
		for _, d := range file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			checkShell(pass, fd, stepOf, report)
		}
	}
}

func checkShell(pass *analysis.Pass, fd *ast.FuncDecl, stepOf func(*types.Func) string, report func(token.Pos, string, string)) {
	var events []event
	var kernels []kernelShell
	var kernelPos []token.Pos
	unlockers := map[types.Object]bool{}
	deferred := map[*ast.CallExpr]bool{}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.DeferStmt:
			deferred[n.Call] = true
		case *ast.AssignStmt:
			if len(n.Rhs) == 1 {
				if call, ok := n.Rhs[0].(*ast.CallExpr); ok {
					if fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func); ok && stepOf(fn) == "lock" {
						for _, lhs := range n.Lhs {
							if id, ok := lhs.(*ast.Ident); ok {
								if obj := pass.TypesInfo.ObjectOf(id); obj != nil {
									if _, isFunc := obj.Type().Underlying().(*types.Signature); isFunc {
										unlockers[obj] = true
									}
								}
							}
						}
					}
				}
			}
		case *ast.CallExpr:
			if id, ok := ast.Unparen(n.Fun).(*ast.Ident); ok && unlockers[pass.TypesInfo.Uses[id]] {
				events = append(events, event{"unlock", n.Pos(), deferred[n]})
				return true
			}
			fn, ok := typeutil.Callee(pass.TypesInfo, n).(*types.Func)
			if !ok {
				return true
			}
			if ks, ok := printedKernel(fn); ok {
				kernels = append(kernels, ks)
				kernelPos = append(kernelPos, n.Pos())
				events = append(events, event{"decide", n.Pos(), false})
			} else if k := stepOf(fn); k != "" {
				events = append(events, event{k, n.Pos(), deferred[n]})
			}
		}
		return true
	})
	if len(kernels) == 0 {
		return
	}
	ks := kernels[0]
	first := map[string]event{}
	for _, e := range events {
		if _, seen := first[e.kind]; !seen {
			first[e.kind] = e
		}
	}
	name := fd.Name.Name
	order := strings.Join(ks.order, ", ")
	why := fmt.Sprintf("the shell order for %s is %s (checked by %s)", ks.fn.Name(), order, ks.checkedBy)
	for _, k := range ks.order {
		if _, ok := first[k]; !ok {
			report(kernelPos[0], "TRG1102", fmt.Sprintf("%s calls %s.%s with no %s step: %s; fix: call a function marked //tribrach:step %s in that order", name, ks.fn.Pkg().Name(), ks.fn.Name(), k, why, k))
			return
		}
	}
	// A deferred step runs when the function returns: after everything else.
	at := func(e event) token.Pos {
		if e.deferred {
			return fd.Body.End()
		}
		return e.pos
	}
	for i := 1; i < len(ks.order); i++ {
		prev, cur := first[ks.order[i-1]], first[ks.order[i]]
		if at(cur) < at(prev) {
			report(cur.pos, "TRG1101", fmt.Sprintf("%s's %s step comes before its %s step: %s; fix: call the steps in that order", name, cur.kind, prev.kind, why))
			return
		}
	}
}
