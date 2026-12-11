package analyzer

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// Purity codes and the model-side reason for each.
var reasons = map[string]string{
	"TRG0301": "the model has no clock: pass the time in as an argument",
	"TRG0302": "the model has no randomness: pass the random value or seed in as an argument",
	"TRG0303": "the model does no I/O: do it in the caller and pass the result in",
	"TRG0304": "the model has no shared mutable state: pass the value in or make it a constant",
	"TRG0305": "the model is sequential: keep goroutines, channels and locks in the caller",
	"TRG0306": "the model's lists have one order and Go map iteration has none: iterate over sorted keys",
	"TRG0307": "everything a linked function calls must be pure too: mark it //tribrach:pure or move the call out",
}

var clockFuncs = map[string]bool{
	"Now": true, "Since": true, "Until": true, "Sleep": true, "Tick": true,
	"After": true, "AfterFunc": true, "NewTimer": true, "NewTicker": true,
}

// ioPackages are packages whose functions all touch the outside world.
var ioPackages = map[string]bool{
	"os": true, "os/exec": true, "os/signal": true, "io/ioutil": true, "io/fs": true,
	"net": true, "net/http": true, "net/rpc": true, "net/smtp": true,
	"syscall": true, "log": true, "log/slog": true, "log/syslog": true,
	"database/sql": true, "plugin": true,
}

func classifyCall(fn *types.Func) string {
	if fn.Pkg() == nil {
		return ""
	}
	path, name := fn.Pkg().Path(), fn.Name()
	switch {
	case path == "time" && clockFuncs[name] && fn.Type().(*types.Signature).Recv() == nil:
		// time.After reads the clock; (time.Time).After compares two times.
		return "TRG0301"
	case path == "math/rand" || path == "math/rand/v2" || path == "crypto/rand":
		return "TRG0302"
	case ioPackages[path] || strings.HasPrefix(path, "net/"):
		return "TRG0303"
	case path == "fmt" && (strings.HasPrefix(name, "Print") || strings.HasPrefix(name, "Fprint") ||
		strings.HasPrefix(name, "Scan") || strings.HasPrefix(name, "Fscan")):
		return "TRG0303"
	case path == "sync" || path == "sync/atomic":
		return "TRG0305"
	}
	return ""
}

func funcName(fn *types.Func) string {
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		return fn.FullName()
	}
	return fn.Pkg().Path() + "." + fn.Name()
}

func checkPurity(pass *analysis.Pass, l Linked, pure map[*types.Func]bool, eff *effects, allow map[string]bool,
	report func(token.Pos, string, string)) {
	subject := l.Decl.Name.Name
	if l.Lean != "" {
		subject = fmt.Sprintf("%s (linked to %s)", subject, l.Lean)
	}
	seen := map[string]bool{}
	flag := func(pos token.Pos, code, what string) {
		if allow[code] || allow[what] || seen[code+what] {
			return
		}
		seen[code+what] = true
		report(pos, code, fmt.Sprintf("%s uses %s; %s", subject, what, reasons[code]))
	}
	// use judges a function that the body calls or takes as a value.
	use := func(pos token.Pos, fn *types.Func) {
		if fn.Pkg() == nil {
			return
		}
		if code := classifyCall(fn); code != "" {
			flag(pos, code, funcName(fn))
		} else if fn.Pkg() == pass.Pkg && !pure[fn.Origin()] {
			if sig, ok := fn.Type().(*types.Signature); ok && !isInterfaceMethod(sig) {
				flag(pos, "TRG0307", funcName(fn.Origin()))
			}
		} else if fn.Pkg() != pass.Pkg && !isPure(pass, fn, pure) {
			// Another package: only what its facts say it reaches.
			if r := eff.of(fn); r != nil {
				r = eff.through(r, fn)
				flag(pos, r.code, r.what)
			}
		}
	}
	called := map[*ast.Ident]bool{}
	ast.Inspect(l.Decl.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			fun := ast.Unparen(x.Fun)
			if ix, ok := fun.(*ast.IndexExpr); ok {
				fun = ix.X
			} else if ix, ok := fun.(*ast.IndexListExpr); ok {
				fun = ix.X
			}
			switch f := fun.(type) {
			case *ast.Ident:
				called[f] = true
			case *ast.SelectorExpr:
				called[f.Sel] = true
			}
			if fn, ok := typeutil.Callee(pass.TypesInfo, x).(*types.Func); ok {
				use(x.Pos(), fn)
			}
		case *ast.Ident:
			if v, ok := pass.TypesInfo.Uses[x].(*types.Var); ok && isPackageVar(v) {
				// What a variable holds may reach an effect
				// (var timeNow = time.Now).
				if r := eff.ofVar(v); r != nil {
					flag(x.Pos(), r.code, r.what)
				}
				// Go can't declare a table or a function constant, so a
				// variable is shared state even if nothing writes it; core
				// #136 proposes recording such reads as assumptions backed
				// by a generated test instead.
				flag(x.Pos(), "TRG0304", "the package variable "+varName(v))
			}
			// A function taken as a value (f := time.Now) is used too.
			if fn, ok := pass.TypesInfo.Uses[x].(*types.Func); ok && !called[x] {
				use(x.Pos(), fn)
			}
		case *ast.GoStmt:
			flag(x.Pos(), "TRG0305", "a goroutine")
		case *ast.SendStmt:
			flag(x.Pos(), "TRG0305", "a channel send")
		case *ast.SelectStmt:
			flag(x.Pos(), "TRG0305", "select")
		case *ast.UnaryExpr:
			if x.Op == token.ARROW {
				flag(x.Pos(), "TRG0305", "a channel receive")
			}
		case *ast.RangeStmt:
			if t := pass.TypesInfo.TypeOf(x.X); t != nil {
				if _, ok := t.Underlying().(*types.Map); ok {
					flag(x.Pos(), "TRG0306", "iteration over a map")
				}
			}
		}
		return true
	})
}

func isInterfaceMethod(sig *types.Signature) bool {
	if sig.Recv() == nil {
		return false
	}
	return types.IsInterface(sig.Recv().Type())
}
