// Package emitc prints lean-go IR as C99 restricted to the subset that
// CompCert accepts and that has no undefined behaviour for any input.
//
// The printer is NOT verified. It is deliberately small and literal: every IR
// variable becomes one C local, every let one assignment, every cases an
// if/else chain over all constructors, and every join a label reached by
// goto. Unsigned arithmetic narrower than 64 bits is computed in uint64_t
// and truncated, so C's integer promotions cannot introduce signed overflow;
// division, remainder and shifts are guarded so that Lean's total
// definitions (x/0 = 0, x%0 = x, shift count modulo width) hold in C.
package emitc

import (
	"fmt"
	"sort"
	"strings"

	"github.com/franchb/lean-compcert/internal/ir"
)

// Kind classifies how an IR type is represented in C.
type Kind int

const (
	KindScalar  Kind = iota // UInt8..UInt64 -> uintN_t
	KindBool                // Bool -> uint8_t holding 0 or 1
	KindEnum                // only field-less constructors -> uint8_t tag
	KindRecord              // one constructor with fields -> struct
	KindVariant             // several constructors, some with fields -> tagged struct
	KindList                // nil | cons elem self, with an explicit capacity -> bounded struct
)

// Type is the C view of one IR type.
type Type struct {
	Name   string // Lean name
	C      string // C type name
	Kind   Kind
	Bits   int // scalars
	Decl   *ir.TypeDecl
	Fields [][]string // per constructor (by index in Decl), C field names
	Elem   string     // lists: element type (Lean name)
	Cap    int        // lists: capacity
	Nil    int        // lists: constructor index of nil
	Cons   int        // lists: constructor index of cons
}

// IsStruct reports whether values of the type are C structs (passed by
// pointer across calls, assigned by value inside a function).
func (t *Type) IsStruct() bool {
	return t.Kind == KindRecord || t.Kind == KindVariant || t.Kind == KindList
}

// CtorIndex returns the constructor's index in the type declaration.
func (t *Type) CtorIndex(name string) (int, bool) {
	if t.Decl == nil {
		return 0, false
	}
	for i, c := range t.Decl.Constructors {
		if c.Name == name {
			return i, true
		}
	}
	return 0, false
}

// Options control the emitter.
type Options struct {
	// ListCaps gives the capacity of every list-shaped recursive type. A
	// recursive type without a capacity is rejected.
	ListCaps map[string]int
}

// Model is the checked C view of a whole program.
type Model struct {
	Prog      *ir.Program
	Types     map[string]*Type
	Order     []string // types in dependency order
	Funcs     map[string]*ir.Function
	FuncOrder []string          // callees before callers
	CName     map[string]string // Lean function name -> C name
	ctorType  map[string]string
	roots     map[string]bool
}

var scalarBits = map[string]int{"UInt8": 8, "UInt16": 16, "UInt32": 32, "UInt64": 64}

// Mangle turns a Lean name into a C identifier. Letters and digits are kept,
// "." becomes "_", "_" becomes "__", and anything else becomes _xHEX_.
// Collisions are rejected by the caller.
func Mangle(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.':
			b.WriteByte('_')
		case r == '_':
			b.WriteString("__")
		default:
			fmt.Fprintf(&b, "_x%X_", r)
		}
	}
	s := b.String()
	if s != "" && s[0] >= '0' && s[0] <= '9' {
		s = "n" + s
	}
	return s
}

// Build checks the program against the supported subset and computes the
// C representation.
func Build(p *ir.Program, opt Options) (*Model, error) {
	m := &Model{Prog: p, Types: map[string]*Type{}, Funcs: map[string]*ir.Function{}, CName: map[string]string{}, ctorType: map[string]string{}, roots: map[string]bool{}}
	m.Types["Bool"] = &Type{Name: "Bool", C: "uint8_t", Kind: KindBool}
	for name, bits := range scalarBits {
		m.Types[name] = &Type{Name: name, C: fmt.Sprintf("uint%d_t", bits), Kind: KindScalar, Bits: bits}
	}
	decls := map[string]*ir.TypeDecl{}
	for i := range p.Types {
		d := &p.Types[i]
		if _, dup := decls[d.Name]; dup {
			return nil, fmt.Errorf("type %s declared twice", d.Name)
		}
		decls[d.Name] = d
		for j, c := range d.Constructors {
			if c.Tag != j {
				return nil, fmt.Errorf("constructor %s has tag %d at index %d", c.Name, c.Tag, j)
			}
			if _, dup := m.ctorType[c.Name]; dup {
				return nil, fmt.Errorf("constructor %s declared twice", c.Name)
			}
			m.ctorType[c.Name] = d.Name
		}
	}
	if d, ok := decls["Bool"]; ok {
		if len(d.Constructors) != 2 || d.Constructors[0].Name != "Bool.false" || d.Constructors[1].Name != "Bool.true" || len(d.Constructors[0].Fields)+len(d.Constructors[1].Fields) != 0 {
			return nil, fmt.Errorf("Bool is not the canonical Lean Bool")
		}
		m.Types["Bool"].Decl = d
	}
	// reaches reports whether type a reaches type b through constructor fields.
	reaches := func(a, b string) bool {
		seen := map[string]bool{}
		var walk func(t string) bool
		walk = func(t string) bool {
			d, ok := decls[t]
			if !ok || seen[t] {
				return false
			}
			seen[t] = true
			for _, c := range d.Constructors {
				for _, f := range c.Fields {
					if f == b || walk(f) {
						return true
					}
				}
			}
			return false
		}
		return walk(a)
	}
	used := map[string]bool{}
	for name, d := range decls {
		if name == "Bool" {
			continue
		}
		if _, ok := scalarBits[name]; ok {
			return nil, fmt.Errorf("type %s shadows a scalar", name)
		}
		t := &Type{Name: name, C: Mangle(name), Decl: d}
		if used[t.C] {
			return nil, fmt.Errorf("C name collision for type %s", name)
		}
		used[t.C] = true
		if len(d.Constructors) == 0 {
			return nil, fmt.Errorf("type %s has no constructors", name)
		}
		if len(d.Constructors) > 255 {
			return nil, fmt.Errorf("type %s has more than 255 constructors", name)
		}
		withFields := 0
		for _, c := range d.Constructors {
			if len(c.Fields) > 0 {
				withFields++
			}
		}
		switch {
		case reaches(name, name):
			if err := m.listShape(t, d, opt, reaches); err != nil {
				return nil, err
			}
		case withFields == 0:
			t.Kind = KindEnum
		case len(d.Constructors) == 1:
			t.Kind = KindRecord
		default:
			t.Kind = KindVariant
		}
		if t.Kind == KindRecord || t.Kind == KindVariant {
			names := p.API.Records[name]
			for ci, c := range d.Constructors {
				var fs []string
				for fi := range c.Fields {
					f := fmt.Sprintf("f%d", fi)
					if t.Kind == KindRecord && len(names) == len(c.Fields) && names[fi] != "" {
						f = Mangle(names[fi])
					}
					if t.Kind == KindVariant {
						f = fmt.Sprintf("c%d_f%d", ci, fi)
					}
					fs = append(fs, f)
				}
				t.Fields = append(t.Fields, fs)
			}
		}
		m.Types[name] = t
	}
	for _, d := range p.Types {
		for _, c := range d.Constructors {
			for _, f := range c.Fields {
				if _, ok := m.Types[f]; !ok {
					return nil, fmt.Errorf("constructor %s has unknown field type %s", c.Name, f)
				}
			}
		}
	}
	// Dependency order: a struct's field types come first. Lists depend on
	// their element only.
	var visit func(n string, stack map[string]bool) error
	done := map[string]bool{}
	visit = func(n string, stack map[string]bool) error {
		t := m.Types[n]
		if done[n] || t.Decl == nil || n == "Bool" {
			return nil
		}
		if stack[n] {
			return fmt.Errorf("type %s is recursive through a non-list shape", n)
		}
		stack[n] = true
		var deps []string
		if t.Kind == KindList {
			deps = []string{t.Elem}
		} else {
			for _, c := range t.Decl.Constructors {
				deps = append(deps, c.Fields...)
			}
		}
		for _, f := range deps {
			if err := visit(f, stack); err != nil {
				return err
			}
		}
		delete(stack, n)
		done[n] = true
		m.Order = append(m.Order, n)
		return nil
	}
	names := make([]string, 0, len(decls))
	for n := range decls {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if err := visit(n, map[string]bool{}); err != nil {
			return nil, err
		}
	}
	for _, r := range p.Roots {
		m.roots[r] = true
	}
	for i := range p.Functions {
		f := &p.Functions[i]
		if _, dup := m.Funcs[f.Name]; dup {
			return nil, fmt.Errorf("function %s declared twice", f.Name)
		}
		m.Funcs[f.Name] = f
		c := Mangle(f.Name)
		if used[c] {
			return nil, fmt.Errorf("C name collision for function %s", f.Name)
		}
		used[c] = true
		m.CName[f.Name] = c
	}
	for _, r := range p.Roots {
		if _, ok := m.Funcs[r]; !ok {
			return nil, fmt.Errorf("root %s has no function", r)
		}
	}
	if err := m.callOrder(); err != nil {
		return nil, err
	}
	for _, n := range m.FuncOrder {
		if err := m.checkFunction(m.Funcs[n]); err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
	}
	return m, nil
}

func (m *Model) listShape(t *Type, d *ir.TypeDecl, opt Options, reaches func(a, b string) bool) error {
	if len(d.Constructors) != 2 {
		return fmt.Errorf("recursive type %s is not list-shaped", d.Name)
	}
	nilIdx, consIdx := -1, -1
	for i, c := range d.Constructors {
		switch {
		case len(c.Fields) == 0:
			nilIdx = i
		case len(c.Fields) == 2 && c.Fields[1] == d.Name && c.Fields[0] != d.Name && !reaches(c.Fields[0], d.Name):
			consIdx = i
		}
	}
	if nilIdx < 0 || consIdx < 0 {
		return fmt.Errorf("recursive type %s is not list-shaped (nil | cons elem self)", d.Name)
	}
	capacity, ok := opt.ListCaps[d.Name]
	if !ok || capacity <= 0 || capacity > 255 {
		return fmt.Errorf("list type %s needs a capacity between 1 and 255 (-list-cap %s=N)", d.Name, d.Name)
	}
	t.Kind, t.Elem, t.Cap, t.Nil, t.Cons = KindList, d.Constructors[consIdx].Fields[0], capacity, nilIdx, consIdx
	return nil
}

// callOrder sorts functions so callees come first and rejects recursion:
// the C has no stack-depth model, so only non-recursive programs are
// emitted.
func (m *Model) callOrder() error {
	state := map[string]int{}
	var visit func(n string) error
	visit = func(n string) error {
		switch state[n] {
		case 1:
			return fmt.Errorf("function %s is recursive; recursion is not supported", n)
		case 2:
			return nil
		}
		state[n] = 1
		var err error
		walk(m.Funcs[n].Body, func(c *ir.Code) {
			if err == nil && c.Op == "let" && c.Value != nil && c.Value.Kind == "call" {
				if _, ok := m.Funcs[c.Value.Name]; !ok {
					err = fmt.Errorf("%s calls unknown function %s", n, c.Value.Name)
					return
				}
				err = visit(c.Value.Name)
			}
		})
		if err != nil {
			return err
		}
		state[n] = 2
		m.FuncOrder = append(m.FuncOrder, n)
		return nil
	}
	names := make([]string, 0, len(m.Funcs))
	for n := range m.Funcs {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if err := visit(n); err != nil {
			return err
		}
	}
	return nil
}

func walk(c *ir.Code, f func(*ir.Code)) {
	if c == nil {
		return
	}
	f(c)
	switch c.Op {
	case "let":
		walk(c.Next, f)
	case "cases":
		for i := range c.Alts {
			walk(c.Alts[i].Body, f)
		}
	case "join":
		walk(c.Join.Body, f)
		walk(c.Next, f)
	}
}

// checkFunction verifies variable typing, scoping-independent uniqueness,
// exhaustive cases and known primitives.
func (m *Model) checkFunction(f *ir.Function) error {
	vars := map[int]string{}
	def := func(p ir.Param) error {
		if _, ok := m.Types[p.Type]; !ok {
			return fmt.Errorf("variable %d has unsupported type %s", p.ID, p.Type)
		}
		if _, dup := vars[p.ID]; dup {
			return fmt.Errorf("variable %d defined twice", p.ID)
		}
		vars[p.ID] = p.Type
		return nil
	}
	if _, ok := m.Types[f.Result]; !ok {
		return fmt.Errorf("unsupported result type %s", f.Result)
	}
	for _, p := range f.Params {
		if err := def(p); err != nil {
			return err
		}
	}
	joins := map[int]*ir.Join{}
	var err error
	walk(f.Body, func(c *ir.Code) {
		if err != nil {
			return
		}
		switch c.Op {
		case "let":
			if c.Bind == nil || c.Value == nil || c.Next == nil {
				err = fmt.Errorf("malformed let")
				return
			}
			err = def(*c.Bind)
		case "cases":
			for _, a := range c.Alts {
				for _, p := range a.Params {
					if err = def(p); err != nil {
						return
					}
				}
			}
		case "join":
			if c.Join == nil || c.Next == nil {
				err = fmt.Errorf("malformed join")
				return
			}
			if _, dup := joins[c.Join.ID]; dup {
				err = fmt.Errorf("join %d defined twice", c.Join.ID)
				return
			}
			joins[c.Join.ID] = c.Join
			for _, p := range c.Join.Params {
				if err = def(p); err != nil {
					return
				}
			}
		case "return", "jump":
		default:
			err = fmt.Errorf("unsupported code operation %q", c.Op)
		}
	})
	if err != nil {
		return err
	}
	typeOf := func(id int) (string, error) {
		t, ok := vars[id]
		if !ok {
			return "", fmt.Errorf("variable %d is not defined", id)
		}
		return t, nil
	}
	want := func(id int, typ string) error {
		t, err := typeOf(id)
		if err != nil {
			return err
		}
		if t != typ {
			return fmt.Errorf("variable %d has type %s, want %s", id, t, typ)
		}
		return nil
	}
	walk(f.Body, func(c *ir.Code) {
		if err != nil {
			return
		}
		switch c.Op {
		case "return":
			err = want(c.Var, f.Result)
		case "jump":
			j, ok := joins[c.Target]
			if !ok || len(j.Params) != len(c.Args) {
				err = fmt.Errorf("jump to unknown join %d or wrong arity", c.Target)
				return
			}
			for i, a := range c.Args {
				if err = want(a, j.Params[i].Type); err != nil {
					return
				}
			}
		case "cases":
			err = m.checkCases(c, want)
		case "let":
			err = m.checkLet(c, want)
		}
	})
	return err
}

func (m *Model) checkCases(c *ir.Code, want func(int, string) error) error {
	t, ok := m.Types[c.Type]
	if !ok || t.Kind == KindScalar {
		return fmt.Errorf("cases over unsupported type %s", c.Type)
	}
	if err := want(c.Var, c.Type); err != nil {
		return err
	}
	seen := map[int]bool{}
	for _, a := range c.Alts {
		i, ok := t.CtorIndex(a.Constructor)
		if !ok {
			return fmt.Errorf("cases on %s has foreign constructor %s", c.Type, a.Constructor)
		}
		if seen[i] {
			return fmt.Errorf("cases on %s repeats %s", c.Type, a.Constructor)
		}
		seen[i] = true
		fields := t.Decl.Constructors[i].Fields
		if len(a.Params) != len(fields) {
			return fmt.Errorf("alternative %s binds %d fields, want %d", a.Constructor, len(a.Params), len(fields))
		}
		for k, p := range a.Params {
			if p.Type != fields[k] {
				return fmt.Errorf("alternative %s field %d has type %s, want %s", a.Constructor, k, p.Type, fields[k])
			}
		}
		if a.Body == nil {
			return fmt.Errorf("alternative %s has no body", a.Constructor)
		}
	}
	if len(seen) != len(t.Decl.Constructors) {
		return fmt.Errorf("cases on %s is not exhaustive", c.Type)
	}
	return nil
}

func (m *Model) checkLet(c *ir.Code, want func(int, string) error) error {
	v := c.Value
	switch v.Kind {
	case "uint8", "uint16", "uint32", "uint64":
		typ := "UInt" + strings.TrimPrefix(v.Kind, "uint")
		if c.Bind.Type != typ || len(v.Args) != 0 {
			return fmt.Errorf("literal of kind %s bound as %s", v.Kind, c.Bind.Type)
		}
		if _, err := parseLiteral(v.Name, scalarBits[typ]); err != nil {
			return err
		}
	case "primitive":
		prim, ok := lookupPrimitive(v.Name)
		if !ok {
			return fmt.Errorf("unsupported primitive %s", v.Name)
		}
		if len(v.Args) != len(prim.params) || c.Bind.Type != prim.result {
			return fmt.Errorf("primitive %s used with wrong arity or result", v.Name)
		}
		for i, a := range v.Args {
			if err := want(a, prim.params[i]); err != nil {
				return err
			}
		}
	case "constructor":
		tn, ok := m.ctorType[v.Name]
		if !ok || tn != c.Bind.Type {
			return fmt.Errorf("constructor %s bound as %s", v.Name, c.Bind.Type)
		}
		t := m.Types[tn]
		i, _ := t.CtorIndex(v.Name)
		fields := t.Decl.Constructors[i].Fields
		if len(v.Args) != len(fields) {
			return fmt.Errorf("constructor %s applied to %d arguments", v.Name, len(v.Args))
		}
		for k, a := range v.Args {
			if err := want(a, fields[k]); err != nil {
				return err
			}
		}
	case "call":
		g := m.Funcs[v.Name]
		if g == nil || len(v.Args) != len(g.Params) || c.Bind.Type != g.Result {
			return fmt.Errorf("call to %s has wrong arity or result", v.Name)
		}
		for k, a := range v.Args {
			if err := want(a, g.Params[k].Type); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unsupported value kind %q", v.Kind)
	}
	return nil
}

// IsRoot reports whether a function is exported.
func (m *Model) IsRoot(name string) bool { return m.roots[name] }
