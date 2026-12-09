package emitc

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// leanSemantics is an independent model of the Lean definitions of the
// unsigned primitives (Init/Data/UInt), used to check the C expressions.
func leanSemantics(name string, a, b uint64) uint64 {
	width, op, _ := strings.Cut(name, ".")
	bits := scalarBits[width]
	mask := ^uint64(0) >> (64 - bits)
	t := func(c bool) uint64 {
		if c {
			return 1
		}
		return 0
	}
	switch op {
	case "add":
		return (a + b) & mask
	case "sub":
		return (a - b) & mask
	case "mul":
		return (a * b) & mask
	case "div":
		if b == 0 {
			return 0
		}
		return a / b
	case "mod":
		if b == 0 {
			return a
		}
		return a % b
	case "land":
		return a & b
	case "lor":
		return a | b
	case "xor":
		return a ^ b
	case "complement":
		return ^a & mask
	case "shiftLeft":
		return (a << (b % uint64(bits))) & mask
	case "shiftRight":
		return a >> (b % uint64(bits))
	case "decEq":
		return t(a == b)
	case "decLt":
		return t(a < b)
	case "decLe":
		return t(a <= b)
	}
	target := scalarBits[strings.TrimPrefix(op, "to")]
	return a & (^uint64(0) >> (64 - target))
}

func allPrimitiveNames() []string {
	var out []string
	for _, w := range []string{"UInt8", "UInt16", "UInt32", "UInt64"} {
		for _, op := range []string{"add", "sub", "mul", "div", "mod", "land", "lor", "xor", "complement", "shiftLeft", "shiftRight", "decEq", "decLt", "decLe"} {
			out = append(out, w+"."+op)
		}
		for _, t := range []string{"UInt8", "UInt16", "UInt32", "UInt64"} {
			if t != w {
				out = append(out, w+".to"+t)
			}
		}
	}
	return out
}

func edgeValues(bits int) []uint64 {
	mask := ^uint64(0) >> (64 - bits)
	set := []uint64{0, 1, 2, 3, 7, 8, 9, 15, 16, 17, 31, 32, 33, 63, 64, 65, 127, 128, 255, 256, 0x7FFF, 0x8000, 0xFFFF, 0x10000, 0x7FFFFFFF, 0x80000000, 0xFFFFFFFF, mask, mask - 1, mask >> 1, (mask >> 1) + 1}
	var out []uint64
	seen := map[uint64]bool{}
	for _, x := range set {
		x &= mask
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// TestPrimitivesAgainstLean compiles every primitive expression with the
// system C compiler (with UBSan when available) and compares it with the
// Lean semantics on edge values. Set LCC_CC to choose the compiler, for
// example LCC_CC=ccomp.
func TestPrimitivesAgainstLean(t *testing.T) {
	cc := os.Getenv("LCC_CC")
	if cc == "" {
		cc = "cc"
	}
	if _, err := exec.LookPath(cc); err != nil {
		t.Skipf("no C compiler %q", cc)
	}
	var src bytes.Buffer
	src.WriteString("#include <stdint.h>\n#include <stdio.h>\n")
	type cse struct {
		name string
		a, b uint64
	}
	var cases []cse
	for i, name := range allPrimitiveNames() {
		p, _ := lookupPrimitive(name)
		width, _, _ := strings.Cut(name, ".")
		ct := fmt.Sprintf("uint%d_t", scalarBits[width])
		rt := fmt.Sprintf("uint%d_t", scalarBits[p.result])
		if p.result == "Bool" {
			rt = "uint8_t"
		}
		args := []string{"v1", "v2"}[:len(p.params)]
		params := []string{ct + " v1", ct + " v2"}[:len(p.params)]
		fmt.Fprintf(&src, "static %s f%d(%s) { return %s; }\n", rt, i, strings.Join(params, ", "), primitiveC(name, args))
		vals := edgeValues(scalarBits[width])
		for _, a := range vals {
			if len(p.params) == 1 {
				cases = append(cases, cse{name, a, 0})
				continue
			}
			for _, b := range vals {
				cases = append(cases, cse{name, a, b})
			}
		}
	}
	index := map[string]int{}
	for i, n := range allPrimitiveNames() {
		index[n] = i
	}
	src.WriteString("int main(void) {\nunsigned i, j;\n")
	for _, bits := range []int{8, 16, 32, 64} {
		vals := edgeValues(bits)
		fmt.Fprintf(&src, "static const unsigned long long e%d[%d] = {", bits, len(vals))
		for k, x := range vals {
			if k > 0 {
				src.WriteString(", ")
			}
			fmt.Fprintf(&src, "%dULL", x)
		}
		src.WriteString("};\n")
	}
	for _, name := range allPrimitiveNames() {
		p, _ := lookupPrimitive(name)
		width, _, _ := strings.Cut(name, ".")
		bits := scalarBits[width]
		n := len(edgeValues(bits))
		ct := fmt.Sprintf("uint%d_t", bits)
		if len(p.params) == 1 {
			fmt.Fprintf(&src, "for (i = 0; i < %d; i++) printf(\"%%llu\\n\", (unsigned long long)f%d((%s)e%d[i]));\n", n, index[name], ct, bits)
		} else {
			fmt.Fprintf(&src, "for (i = 0; i < %d; i++) for (j = 0; j < %d; j++) printf(\"%%llu\\n\", (unsigned long long)f%d((%s)e%d[i], (%s)e%d[j]));\n", n, n, index[name], ct, bits, ct, bits)
		}
	}
	src.WriteString("return 0;\n}\n")
	dir := t.TempDir()
	cfile := filepath.Join(dir, "p.c")
	if err := os.WriteFile(cfile, src.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "p")
	flags := []string{"-O1", "-o", bin, cfile}
	if !strings.Contains(cc, "ccomp") {
		flags = append([]string{"-std=c99", "-Wall", "-Werror", "-fsanitize=undefined", "-fno-sanitize-recover=all"}, flags...)
	}
	if out, err := exec.Command(cc, flags...).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", cc, err, out)
	}
	out, err := exec.Command(bin).Output()
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	sc := bufio.NewScanner(bytes.NewReader(out))
	for i, c := range cases {
		if !sc.Scan() {
			t.Fatalf("missing output for case %d", i)
		}
		got, _ := strconv.ParseUint(sc.Text(), 10, 64)
		if want := leanSemantics(c.name, c.a, c.b); got != want {
			t.Errorf("%s(%d, %d) = %d in C, %d in Lean", c.name, c.a, c.b, got, want)
		}
	}
	t.Logf("%d primitive cases checked with %s", len(cases), cc)
}
