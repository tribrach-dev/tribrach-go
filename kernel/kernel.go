package kernel

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Ty is a kernel type: "int", "str", "bool", a named declaration, or an
// optional.
type Ty struct {
	Scalar string // "int", "str" or "bool"; empty for Named or Opt
	Named  string
	Opt    *Ty
}

func (t Ty) String() string {
	switch {
	case t.Scalar != "":
		return t.Scalar
	case t.Opt != nil:
		return "opt " + t.Opt.String()
	}
	return t.Named
}

func (t Ty) Equal(u Ty) bool {
	if t.Opt != nil || u.Opt != nil {
		return t.Opt != nil && u.Opt != nil && t.Opt.Equal(*u.Opt)
	}
	return t.Scalar == u.Scalar && t.Named == u.Named
}

func (t Ty) isScalar() bool { return t.Scalar != "" }

func (t *Ty) UnmarshalJSON(data []byte) error {
	var s string
	if json.Unmarshal(data, &s) == nil {
		if s != "int" && s != "str" && s != "bool" {
			return fmt.Errorf("unknown type %q", s)
		}
		t.Scalar = s
		return nil
	}
	var m struct {
		Named *string
		Opt   *Ty
	}
	if err := strictUnmarshal(data, &m); err != nil {
		return err
	}
	if m.Named != nil {
		t.Named = *m.Named
		return nil
	}
	if m.Opt == nil {
		return fmt.Errorf("unknown type %s", data)
	}
	t.Opt = m.Opt
	return nil
}

type FieldDecl struct {
	Name string `json:"name"`
	Type Ty     `json:"type"`
}

type Case struct {
	Tag    string      `json:"tag"`
	Fields []FieldDecl `json:"fields"`
}

// Decl is a record, an enum or a tagged union; exactly one of the name
// fields is set.
type Decl struct {
	Record string
	Enum   string
	Union  string
	Fields []FieldDecl // a record's
	Cases  []string    // an enum's
	UCases []Case      // a union's
}

func (d Decl) Name() string { return d.Record + d.Enum + d.Union }

func (d *Decl) UnmarshalJSON(data []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	switch {
	case m["record"] != nil:
		json.Unmarshal(m["record"], &d.Record)
		return json.Unmarshal(m["fields"], &d.Fields)
	case m["enum"] != nil:
		json.Unmarshal(m["enum"], &d.Enum)
		return json.Unmarshal(m["cases"], &d.Cases)
	case m["union"] != nil:
		json.Unmarshal(m["union"], &d.Union)
		return json.Unmarshal(m["cases"], &d.UCases)
	}
	return fmt.Errorf("unknown declaration %s", data)
}

// Expr is one kernel expression; Op names its form ("var", "int", "str",
// "bool", "get", "eq", "and", "not", "if", "is", "val", "mk").
type Expr struct {
	Op     string
	Name   string // var's parameter, get's field, is's and mk's tag
	Type   string // mk's type
	Int    int64
	Str    string
	Bool   bool
	Args   []*Expr // get, not, val: one; eq, and: two; if: three
	Fields []NamedExpr
}

type NamedExpr struct {
	Name string
	Expr *Expr
}

func (e *Expr) UnmarshalJSON(data []byte) error {
	var m map[string]json.RawMessage
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := d.Decode(&m); err != nil {
		return err
	}
	one := func(k string) error {
		var a Expr
		e.Args = []*Expr{&a}
		return json.Unmarshal(m[k], &a)
	}
	switch {
	case m["var"] != nil:
		e.Op = "var"
		return json.Unmarshal(m["var"], &e.Name)
	case m["int"] != nil:
		e.Op = "int"
		var v Val
		if err := v.UnmarshalJSON([]byte(`{"int":` + string(m["int"]) + `}`)); err != nil {
			return err
		}
		e.Int = v.Int
	case m["str"] != nil:
		e.Op = "str"
		return json.Unmarshal(m["str"], &e.Str)
	case m["bool"] != nil:
		e.Op = "bool"
		return json.Unmarshal(m["bool"], &e.Bool)
	case m["get"] != nil:
		e.Op = "get"
		json.Unmarshal(m["field"], &e.Name)
		return one("get")
	case m["eq"] != nil, m["and"] != nil:
		e.Op = "eq"
		if m["and"] != nil {
			e.Op = "and"
		}
		if err := json.Unmarshal(m[e.Op], &e.Args); err != nil {
			return err
		}
		if len(e.Args) != 2 {
			return fmt.Errorf("%s takes two expressions", e.Op)
		}
	case m["not"] != nil:
		e.Op = "not"
		return one("not")
	case m["if"] != nil:
		e.Op = "if"
		var c, t, f Expr
		e.Args = []*Expr{&c, &t, &f}
		for i, k := range []string{"if", "then", "else"} {
			if err := json.Unmarshal(m[k], e.Args[i]); err != nil {
				return err
			}
		}
	case m["is"] != nil:
		e.Op = "is"
		json.Unmarshal(m["tag"], &e.Name)
		return one("is")
	case m["val"] != nil:
		e.Op = "val"
		return one("val")
	case m["mk"] != nil:
		e.Op = "mk"
		json.Unmarshal(m["mk"], &e.Type)
		json.Unmarshal(m["tag"], &e.Name)
		var pairs [][2]json.RawMessage
		if err := json.Unmarshal(m["fields"], &pairs); err != nil {
			return err
		}
		for _, p := range pairs {
			var n string
			var x Expr
			if err := json.Unmarshal(p[0], &n); err != nil {
				return err
			}
			if err := json.Unmarshal(p[1], &x); err != nil {
				return err
			}
			e.Fields = append(e.Fields, NamedExpr{n, &x})
		}
	default:
		return fmt.Errorf("unknown expression %s", data)
	}
	return nil
}

type Param struct {
	Name string `json:"name"`
	Type Ty     `json:"type"`
}

// Input is one named value of a case.
type Input struct {
	Name string
	Val  Val
}

func (in *Input) UnmarshalJSON(data []byte) error {
	var p [2]json.RawMessage
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	if err := json.Unmarshal(p[0], &in.Name); err != nil {
		return err
	}
	return json.Unmarshal(p[1], &in.Val)
}

type KernelCase struct {
	Inputs []Input `json:"inputs"`
	Output Val     `json:"output"`
}

// ShellStep is one step of the host's shell: "lock", "read", "decide"
// (calling the kernel), "write" or "unlock".
type ShellStep struct {
	Step   string `json:"step"`
	Detail string `json:"detail"`
}

// Shell is the order the host's shell must call its steps in, and the Lean
// check (CheckedBy) that shows the order is safe under concurrency.
type Shell struct {
	CheckedBy string      `json:"checkedBy"`
	Steps     []ShellStep `json:"steps"`
}

// Kernel is a tribrach.kernel.v1 file.
type Kernel struct {
	Format  string       `json:"format"`
	ID      string       `json:"id"`
	Lean    string       `json:"lean"`
	Theorem string       `json:"theorem"`
	Decls   []Decl       `json:"decls"`
	Params  []Param      `json:"params"`
	Result  Ty           `json:"result"`
	Body    Expr         `json:"body"`
	Cases   []KernelCase `json:"cases"`
	Shell   *Shell       `json:"shell"`
}

// Parse reads a kernel file and checks its format.
func Parse(data []byte) (*Kernel, error) {
	var k Kernel
	if err := json.Unmarshal(data, &k); err != nil {
		return nil, err
	}
	if k.Format != "tribrach.kernel.v1" {
		return nil, fmt.Errorf("format is %q, not tribrach.kernel.v1", k.Format)
	}
	return &k, nil
}

// Read parses the kernel file at path.
func Read(path string) (*Kernel, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	k, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return k, nil
}

func strictUnmarshal(data []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(v)
}

func lowerFirst(s string) string { return strings.ToLower(s[:1]) + s[1:] }
