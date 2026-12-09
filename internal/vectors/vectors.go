// Package vectors generates differential test inputs for the roots of a
// program, a C harness that runs them through the emitted C, and a Lean
// oracle that runs them through the original Lean functions. Both sides read
// the same token stream and print results in the same text format, so the
// outputs must be byte-identical.
//
// Token encoding of a value: a scalar is its decimal value; Bool and enums
// are their constructor tag; a record is its fields in order; a variant is
// its tag followed by that constructor's fields; a list is its length
// followed by its elements, head first.
//
// Printed format: scalars and tags in decimal, records as {a b}, variants as
// <tag a b>, lists as [a b]. A C list whose overflow flag is set prints
// !OVERFLOW, which never matches Lean.
package vectors

import (
	"bytes"
	"fmt"
	"math/big"
	"strings"

	"github.com/franchb/lean-compcert/internal/emitc"
	"github.com/franchb/lean-compcert/internal/ir"
)

// Options bound the generated vectors.
type Options struct {
	// Exhaustive is the largest input space enumerated completely.
	Exhaustive int
	// Sampled is the number of vectors drawn when the space is larger.
	Sampled int
	// Seed makes sampling deterministic.
	Seed uint64
}

// value is a test input as its token list plus its C and Lean spellings.
type value struct {
	tokens []string
}

// RootReport says how a root was covered.
type RootReport struct {
	Root       string
	Space      string // size of the full input space, or "infinite"
	Vectors    int
	Exhaustive bool
}

// Result holds the generated files.
type Result struct {
	Vectors []byte // one line per call: root index, then argument tokens
	Harness []byte // C main
	Oracle  []byte // Lean main
	Report  []RootReport
}

type gen struct {
	m   *emitc.Model
	opt Options
	rng uint64
}

func (g *gen) next() uint64 {
	// splitmix64
	g.rng += 0x9E3779B97F4A7C15
	z := g.rng
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

// samples returns candidate values of a type and whether they are all of
// its values.
func (g *gen) samples(typ string, depth int) ([]value, bool) {
	t := g.m.Types[typ]
	switch t.Kind {
	case emitc.KindScalar:
		if t.Bits == 8 {
			out := make([]value, 256)
			for i := range out {
				out[i] = value{[]string{fmt.Sprint(i)}}
			}
			return out, true
		}
		max := ^uint64(0) >> (64 - t.Bits)
		seen := map[uint64]bool{}
		var out []value
		add := func(x uint64) {
			x &= max
			if !seen[x] {
				seen[x] = true
				out = append(out, value{[]string{fmt.Sprint(x)}})
			}
		}
		for _, x := range []uint64{0, 1, 2, 3, 7, 8, 15, 16, 17, 31, 32, 33, 63, 64, 65, 127, 128, 255, 256, 0xFFFF, 0x10000, 0xFFFFFFFF, 0x100000000} {
			if x <= max {
				add(x)
			}
		}
		for _, x := range []uint64{max, max - 1, max >> 1, (max >> 1) + 1} {
			add(x)
		}
		for i := 0; i < 24; i++ {
			add(g.next())
		}
		return out, false
	case emitc.KindBool, emitc.KindEnum:
		out := make([]value, len(t.Decl.Constructors))
		for i := range out {
			out[i] = value{[]string{fmt.Sprint(i)}}
		}
		return out, true
	case emitc.KindRecord, emitc.KindVariant:
		var out []value
		all := true
		for ci, c := range t.Decl.Constructors {
			var lists [][]value
			for _, f := range c.Fields {
				s, ex := g.samples(f, depth+1)
				all = all && ex
				lists = append(lists, s)
			}
			prefix := []string{}
			if t.Kind == emitc.KindVariant {
				prefix = []string{fmt.Sprint(ci)}
			}
			combos, ex := g.product(lists, 64)
			all = all && ex
			for _, cmb := range combos {
				v := value{append([]string{}, prefix...)}
				for _, x := range cmb {
					v.tokens = append(v.tokens, x.tokens...)
				}
				out = append(out, v)
			}
		}
		return out, all
	case emitc.KindList:
		elems, _ := g.samples(t.Elem, depth+1)
		out := []value{{[]string{"0"}}}
		for _, e := range elems {
			out = append(out, value{append([]string{"1"}, e.tokens...)})
		}
		if t.Cap >= 2 {
			for i := 0; i < 16; i++ {
				a, b := elems[g.next()%uint64(len(elems))], elems[g.next()%uint64(len(elems))]
				v := value{[]string{"2"}}
				v.tokens = append(append(v.tokens, a.tokens...), b.tokens...)
				out = append(out, v)
			}
		}
		return out, false
	}
	panic("unreachable")
}

// product returns the cartesian product, or a deterministic sample of
// limit tuples when it is larger. ok reports a complete product.
func (g *gen) product(lists [][]value, limit int) ([][]value, bool) {
	size := 1
	for _, l := range lists {
		size *= len(l)
		if size > limit {
			break
		}
	}
	if size <= limit {
		out := [][]value{{}}
		for _, l := range lists {
			var next [][]value
			for _, prefix := range out {
				for _, x := range l {
					next = append(next, append(append([]value{}, prefix...), x))
				}
			}
			out = next
		}
		return out, true
	}
	out := make([][]value, 0, limit)
	for i := 0; i < limit; i++ {
		row := make([]value, len(lists))
		for k, l := range lists {
			row[k] = l[g.next()%uint64(len(l))]
		}
		out = append(out, row)
	}
	return out, false
}

func spaceOf(m *emitc.Model, typ string) *big.Int {
	t := m.Types[typ]
	switch t.Kind {
	case emitc.KindScalar:
		return new(big.Int).Lsh(big.NewInt(1), uint(t.Bits))
	case emitc.KindBool, emitc.KindEnum:
		return big.NewInt(int64(len(t.Decl.Constructors)))
	case emitc.KindRecord, emitc.KindVariant:
		total := big.NewInt(0)
		for _, c := range t.Decl.Constructors {
			p := big.NewInt(1)
			for _, f := range c.Fields {
				s := spaceOf(m, f)
				if s == nil {
					return nil
				}
				p.Mul(p, s)
			}
			total.Add(total, p)
		}
		return total
	}
	return nil // lists: unbounded in Lean
}

// Generate builds vectors, harness and oracle for every root.
func Generate(m *emitc.Model, header string, opt Options) (*Result, error) {
	g := &gen{m: m, opt: opt, rng: opt.Seed}
	res := &Result{}
	var vec bytes.Buffer
	for ri, r := range m.Prog.Roots {
		f := m.Funcs[r]
		space := big.NewInt(1)
		var lists [][]value
		complete := true
		for _, p := range f.Params {
			if s := spaceOf(m, p.Type); s != nil && space != nil {
				space.Mul(space, s)
			} else {
				space = nil
			}
			s, ex := g.samples(p.Type, 0)
			complete = complete && ex
			lists = append(lists, s)
		}
		var combos [][]value
		exhaustive := false
		if space != nil && space.IsInt64() && space.Int64() <= int64(opt.Exhaustive) && complete {
			combos, exhaustive = g.product(lists, opt.Exhaustive)
		} else {
			combos, _ = g.product(lists, opt.Sampled)
		}
		spaceText := "unbounded"
		if space != nil {
			spaceText = space.String()
		}
		res.Report = append(res.Report, RootReport{Root: r, Space: spaceText, Vectors: len(combos), Exhaustive: exhaustive})
		for _, cmb := range combos {
			fields := []string{fmt.Sprint(ri)}
			for _, x := range cmb {
				fields = append(fields, x.tokens...)
			}
			vec.WriteString(strings.Join(fields, " "))
			vec.WriteString("\n")
		}
	}
	res.Vectors = vec.Bytes()
	res.Harness = harnessC(m, header, res.Vectors)
	res.Oracle = oracleLean(m)
	return res, nil
}

// Harness renders a C harness for an existing vector file.
func Harness(m *emitc.Model, header string, vec []byte) []byte {
	return harnessC(m, header, vec)
}

var _ = ir.Schema
