package kernel

import "fmt"

// Eval is eval in Tribrach.Kernel: what the expression means given the
// parameters' values. It is the reference printed code is compared with.
func Eval(env map[string]Val, e *Expr) Val {
	switch e.Op {
	case "var":
		if v, ok := env[e.Name]; ok {
			return v
		}
		return NoneVal()
	case "int":
		return IntVal(e.Int)
	case "str":
		return StrVal(e.Str)
	case "bool":
		return BoolVal(e.Bool)
	case "get":
		return Eval(env, e.Args[0]).Field(e.Name)
	case "eq":
		a, b := Eval(env, e.Args[0]), Eval(env, e.Args[1])
		return BoolVal(a.Kind == b.Kind && (a.Kind == Int || a.Kind == Str || a.Kind == Bool) && Equal(a, b))
	case "and":
		return BoolVal(isTrue(Eval(env, e.Args[0])) && isTrue(Eval(env, e.Args[1])))
	case "not":
		return BoolVal(!isTrue(Eval(env, e.Args[0])))
	case "if":
		if isTrue(Eval(env, e.Args[0])) {
			return Eval(env, e.Args[1])
		}
		return Eval(env, e.Args[2])
	case "is":
		return BoolVal(Eval(env, e.Args[0]).TagOf() == e.Name)
	case "val":
		if v := Eval(env, e.Args[0]); v.Kind == Some {
			return *v.Elem
		}
		return NoneVal()
	case "mk":
		fs := make([]Field, len(e.Fields))
		for i, f := range e.Fields {
			fs[i] = Field{f.Name, Eval(env, f.Expr)}
		}
		return ObjVal(e.Name, fs...)
	}
	panic("unknown expression " + e.Op)
}

func isTrue(v Val) bool { return v.Kind == Bool && v.Bool }

// Disagreements lists the cases whose output the body doesn't give.
func (k *Kernel) Disagreements() []int {
	var bad []int
	for i, c := range k.Cases {
		env := map[string]Val{}
		for _, in := range c.Inputs {
			env[in.Name] = in.Val
		}
		if !Equal(Eval(env, &k.Body), c.Output) {
			bad = append(bad, i)
		}
	}
	return bad
}

func (k *Kernel) decl(name string) (Decl, bool) {
	for _, d := range k.Decls {
		if d.Name() == name {
			return d, true
		}
	}
	return Decl{}, false
}

func (k *Kernel) param(name string) (Param, bool) {
	for _, p := range k.Params {
		if p.Name == name {
			return p, true
		}
	}
	return Param{}, false
}

var boolTy = Ty{Scalar: "bool"}

func fieldsMatch(want []FieldDecl, got []NamedExpr, tys []Ty) bool {
	if len(want) != len(got) {
		return false
	}
	for i := range want {
		if want[i].Name != got[i].Name || !want[i].Type.Equal(tys[i]) {
			return false
		}
	}
	return true
}

// Infer is infer in Tribrach.Kernel: the expression's type, or why it has
// none.
func (k *Kernel) Infer(e *Expr) (Ty, error) {
	switch e.Op {
	case "var":
		p, ok := k.param(e.Name)
		if !ok {
			return Ty{}, fmt.Errorf("unknown parameter %s", e.Name)
		}
		return p.Type, nil
	case "int", "str", "bool":
		return Ty{Scalar: e.Op}, nil
	case "get":
		t, err := k.Infer(e.Args[0])
		if err != nil {
			return t, err
		}
		d, ok := k.decl(t.Named)
		if t.Named == "" || !ok || d.Record == "" {
			return Ty{}, fmt.Errorf("get %s needs a record, not %s", e.Name, t)
		}
		for _, f := range d.Fields {
			if f.Name == e.Name {
				return f.Type, nil
			}
		}
		return Ty{}, fmt.Errorf("%s has no field %s", t.Named, e.Name)
	case "eq":
		a, err := k.Infer(e.Args[0])
		if err != nil {
			return a, err
		}
		b, err := k.Infer(e.Args[1])
		if err != nil {
			return b, err
		}
		if a.isScalar() && a.Equal(b) {
			return boolTy, nil
		}
		return Ty{}, fmt.Errorf("eq compares two values of one scalar type, not %s and %s", a, b)
	case "and":
		a, err := k.Infer(e.Args[0])
		if err != nil {
			return a, err
		}
		b, err := k.Infer(e.Args[1])
		if err != nil {
			return b, err
		}
		if a.Equal(boolTy) && b.Equal(boolTy) {
			return boolTy, nil
		}
		return Ty{}, fmt.Errorf("and needs two bools")
	case "not":
		a, err := k.Infer(e.Args[0])
		if err != nil {
			return a, err
		}
		if a.Equal(boolTy) {
			return boolTy, nil
		}
		return Ty{}, fmt.Errorf("not needs a bool")
	case "if":
		c, err := k.Infer(e.Args[0])
		if err != nil {
			return c, err
		}
		if !c.Equal(boolTy) {
			return Ty{}, fmt.Errorf("if needs a bool condition")
		}
		t, err := k.Infer(e.Args[1])
		if err != nil {
			return t, err
		}
		f, err := k.Infer(e.Args[2])
		if err != nil {
			return f, err
		}
		if t.Equal(f) {
			return t, nil
		}
		return Ty{}, fmt.Errorf("if branches differ: %s and %s", t, f)
	case "is":
		t, err := k.Infer(e.Args[0])
		if err != nil {
			return t, err
		}
		if t.Opt != nil {
			if e.Name == "none" || e.Name == "some" {
				return boolTy, nil
			}
			return Ty{}, fmt.Errorf("an optional is none or some, not %s", e.Name)
		}
		if d, ok := k.decl(t.Named); t.Named != "" && ok {
			if d.Enum != "" {
				for _, c := range d.Cases {
					if c == e.Name {
						return boolTy, nil
					}
				}
				return Ty{}, fmt.Errorf("%s has no case %s", t.Named, e.Name)
			}
			if d.Union != "" {
				for _, c := range d.UCases {
					if c.Tag == e.Name {
						return boolTy, nil
					}
				}
				return Ty{}, fmt.Errorf("%s has no case %s", t.Named, e.Name)
			}
		}
		return Ty{}, fmt.Errorf("is %s needs an enum, union or optional, not %s", e.Name, t)
	case "val":
		t, err := k.Infer(e.Args[0])
		if err != nil {
			return t, err
		}
		if t.Opt == nil {
			return Ty{}, fmt.Errorf("val needs an optional, not %s", t)
		}
		return *t.Opt, nil
	case "mk":
		tys := make([]Ty, len(e.Fields))
		for i, f := range e.Fields {
			t, err := k.Infer(f.Expr)
			if err != nil {
				return t, err
			}
			tys[i] = t
		}
		ok := false
		if d, found := k.decl(e.Type); found {
			switch {
			case d.Record != "":
				ok = e.Name == "" && fieldsMatch(d.Fields, e.Fields, tys)
			case d.Enum != "":
				for _, c := range d.Cases {
					ok = ok || (c == e.Name && len(e.Fields) == 0)
				}
			default:
				for _, c := range d.UCases {
					if c.Tag == e.Name {
						ok = fieldsMatch(c.Fields, e.Fields, tys)
						break
					}
				}
			}
		}
		if ok {
			return Ty{Named: e.Type}, nil
		}
		return Ty{}, fmt.Errorf("mk %s %s: no such case, or its fields differ", e.Type, e.Name)
	}
	return Ty{}, fmt.Errorf("unknown expression %s", e.Op)
}

// TypeErrors is Kernel.typeErrors in core: why the kernel can't be
// printed. Empty means it is well formed.
func (k *Kernel) TypeErrors() []string {
	var errs []string
	count := map[string]int{}
	var names []string
	for _, d := range k.Decls {
		if count[d.Name()]++; count[d.Name()] == 2 {
			names = append(names, d.Name())
		}
	}
	for _, n := range names {
		errs = append(errs, n+" is declared twice")
	}
	pc := map[string]int{}
	for _, p := range k.Params {
		if pc[p.Name]++; pc[p.Name] == 2 {
			errs = append(errs, "parameter "+p.Name+" appears twice")
		}
	}
	var tyOk func(Ty) bool
	tyOk = func(t Ty) bool {
		if t.Opt != nil {
			return tyOk(*t.Opt)
		}
		return t.Named == "" || count[t.Named] > 0
	}
	var tys []Ty
	for _, d := range k.Decls {
		for _, f := range d.Fields {
			tys = append(tys, f.Type)
		}
		for _, c := range d.UCases {
			for _, f := range c.Fields {
				tys = append(tys, f.Type)
			}
		}
	}
	for _, p := range k.Params {
		tys = append(tys, p.Type)
	}
	tys = append(tys, k.Result)
	for _, t := range tys {
		if !tyOk(t) {
			errs = append(errs, "unknown type "+t.String())
		}
	}
	if k.Shell != nil {
		decides := 0
		for _, st := range k.Shell.Steps {
			switch st.Step {
			case "decide":
				decides++
			case "lock", "read", "write", "unlock":
			default:
				errs = append(errs, "unknown shell step "+st.Step)
			}
		}
		if decides != 1 {
			errs = append(errs, "a shell calls the kernel (decide) exactly once")
		}
	}
	t, err := k.Infer(&k.Body)
	switch {
	case err != nil:
		errs = append(errs, err.Error())
	case !t.Equal(k.Result):
		errs = append(errs, fmt.Sprintf("the body is %s, not %s", t, k.Result))
	}
	return errs
}
