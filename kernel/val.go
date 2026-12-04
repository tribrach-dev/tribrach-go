// Package kernel reads Tribrach kernels (tribrach.kernel.v1): pure
// decisions that core proved equal to a Lean definition and exported with
// cases. Print writes a kernel as Go; Replay checks what was printed
// against the cases. Eval and TypeErrors follow Tribrach.Kernel in core and
// pass core's kernels.json conformance cases.
package kernel

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Kind says which form a Val has.
type Kind int

const (
	Int Kind = iota
	Str
	Bool
	None
	Some
	Obj
)

// Val is a kernel value: a scalar, none, some, or an object. A record is an
// object with the empty tag; an enum or union case is an object tagged with
// the case's name.
type Val struct {
	Kind   Kind
	Int    int64
	Str    string
	Bool   bool
	Elem   *Val
	Tag    string
	Fields []Field
}

// Field is one named value inside an object, in declared order.
type Field struct {
	Name string
	Val  Val
}

func IntVal(n int64) Val      { return Val{Kind: Int, Int: n} }
func StrVal(s string) Val     { return Val{Kind: Str, Str: s} }
func BoolVal(b bool) Val      { return Val{Kind: Bool, Bool: b} }
func NoneVal() Val            { return Val{Kind: None} }
func SomeVal(v Val) Val       { return Val{Kind: Some, Elem: &v} }
func F(n string, v Val) Field { return Field{n, v} }

// ObjVal is an object with the given tag and fields.
func ObjVal(tag string, fs ...Field) Val { return Val{Kind: Obj, Tag: tag, Fields: fs} }

// Equal is Val.beq in core: same form, same tag, same fields in the same order.
func Equal(a, b Val) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case Int:
		return a.Int == b.Int
	case Str:
		return a.Str == b.Str
	case Bool:
		return a.Bool == b.Bool
	case None:
		return true
	case Some:
		return Equal(*a.Elem, *b.Elem)
	}
	if a.Tag != b.Tag || len(a.Fields) != len(b.Fields) {
		return false
	}
	for i := range a.Fields {
		if a.Fields[i].Name != b.Fields[i].Name || !Equal(a.Fields[i].Val, b.Fields[i].Val) {
			return false
		}
	}
	return true
}

// Field returns the named field of an object, or none.
func (v Val) Field(name string) Val {
	if v.Kind == Obj {
		for _, f := range v.Fields {
			if f.Name == name {
				return f.Val
			}
		}
	}
	return NoneVal()
}

// TagOf is Val.tag in core: an object's tag, "none", "some", or "".
func (v Val) TagOf() string {
	switch v.Kind {
	case Obj:
		return v.Tag
	case None:
		return "none"
	case Some:
		return "some"
	}
	return ""
}

func (v Val) String() string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (v Val) MarshalJSON() ([]byte, error) {
	switch v.Kind {
	case Int:
		return []byte(`{"int":` + strconv.FormatInt(v.Int, 10) + `}`), nil
	case Str:
		s, _ := json.Marshal(v.Str)
		return []byte(`{"str":` + string(s) + `}`), nil
	case Bool:
		return []byte(`{"bool":` + strconv.FormatBool(v.Bool) + `}`), nil
	case None:
		return []byte(`{"none":null}`), nil
	case Some:
		inner, err := v.Elem.MarshalJSON()
		return []byte(`{"some":` + string(inner) + `}`), err
	}
	var b strings.Builder
	t, _ := json.Marshal(v.Tag)
	b.WriteString(`{"tag":` + string(t) + `,"fields":[`)
	for i, f := range v.Fields {
		if i > 0 {
			b.WriteString(",")
		}
		n, _ := json.Marshal(f.Name)
		inner, err := f.Val.MarshalJSON()
		if err != nil {
			return nil, err
		}
		b.WriteString("[" + string(n) + "," + string(inner) + "]")
	}
	b.WriteString("]}")
	return []byte(b.String()), nil
}

func (v *Val) UnmarshalJSON(data []byte) error {
	var m map[string]json.RawMessage
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := d.Decode(&m); err != nil {
		return fmt.Errorf("a value is an object: %w", err)
	}
	if raw, ok := m["tag"]; ok && len(m) == 2 {
		v.Kind = Obj
		if err := json.Unmarshal(raw, &v.Tag); err != nil {
			return err
		}
		var pairs [][2]json.RawMessage
		if err := json.Unmarshal(m["fields"], &pairs); err != nil {
			return fmt.Errorf("fields are [name, value] pairs: %w", err)
		}
		v.Fields = make([]Field, len(pairs))
		for i, p := range pairs {
			if err := json.Unmarshal(p[0], &v.Fields[i].Name); err != nil {
				return err
			}
			if err := json.Unmarshal(p[1], &v.Fields[i].Val); err != nil {
				return err
			}
		}
		return nil
	}
	if len(m) != 1 {
		return fmt.Errorf("unknown value %s", data)
	}
	for k, raw := range m {
		switch k {
		case "int":
			v.Kind = Int
			n, err := strconv.ParseInt(string(raw), 10, 64)
			if err != nil {
				return fmt.Errorf("int %s: %w", raw, err)
			}
			v.Int = n
		case "str":
			v.Kind = Str
			return json.Unmarshal(raw, &v.Str)
		case "bool":
			v.Kind = Bool
			return json.Unmarshal(raw, &v.Bool)
		case "none":
			v.Kind = None
		case "some":
			v.Kind = Some
			v.Elem = new(Val)
			return json.Unmarshal(raw, v.Elem)
		default:
			return fmt.Errorf("unknown value %s", data)
		}
	}
	return nil
}

// The As functions read a value as the Go type printed code uses; they
// fail when the value has another form.

func AsInt(v Val) (int64, error) {
	if v.Kind != Int {
		return 0, fmt.Errorf("want an int, got %s", v)
	}
	return v.Int, nil
}

func AsStr(v Val) (string, error) {
	if v.Kind != Str {
		return "", fmt.Errorf("want a str, got %s", v)
	}
	return v.Str, nil
}

func AsBool(v Val) (bool, error) {
	if v.Kind != Bool {
		return false, fmt.Errorf("want a bool, got %s", v)
	}
	return v.Bool, nil
}

// AsObj checks v is an object and returns its tag.
func AsObj(v Val) (string, error) {
	if v.Kind != Obj {
		return "", fmt.Errorf("want an object, got %s", v)
	}
	return v.Tag, nil
}

// Get returns an object's named field, failing if it has none.
func Get(v Val, name string) (Val, error) {
	for _, f := range v.Fields {
		if f.Name == name {
			return f.Val, nil
		}
	}
	return Val{}, fmt.Errorf("no field %s in %s", name, v)
}
