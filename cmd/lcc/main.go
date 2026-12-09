// Command lcc prints lean-go IR as CompCert-compatible C99 and generates
// differential tests against the Lean source.
//
//	lcc emit    -ir X.ir.json -out DIR -base NAME [-list-cap T=N ...]
//	lcc harness -ir X.ir.json -out DIR -base NAME -vectors FILE [-list-cap T=N ...]
//	lcc kernel-check -ir X.ir.json -out DIR -base NAME -vectors FILE -observed FILE [-max-cases N]
//	lcc vectors -ir X.ir.json -out DIR -base NAME [-list-cap T=N ...] [-exhaustive N] [-sampled N] [-seed S]
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/franchb/lean-compcert/internal/emitc"
	"github.com/franchb/lean-compcert/internal/ir"
	"github.com/franchb/lean-compcert/internal/vectors"
)

type caps map[string]int

func (c caps) String() string { return fmt.Sprint(map[string]int(c)) }
func (c caps) Set(s string) error {
	name, n, ok := strings.Cut(s, "=")
	if !ok {
		return fmt.Errorf("want TYPE=N")
	}
	v, err := strconv.Atoi(n)
	if err != nil {
		return err
	}
	c[name] = v
	return nil
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	if err := run(os.Args[1], os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "lcc:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: lcc emit|vectors|harness|kernel-check -ir FILE -out DIR -base NAME [-list-cap TYPE=N]")
	os.Exit(2)
}

func run(cmd string, args []string) error {
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	irPath := fs.String("ir", "", "lean-go IR file (lean-go-ir/v25)")
	out := fs.String("out", "", "output directory")
	base := fs.String("base", "", "file stem of the generated C")
	listCaps := caps{}
	fs.Var(listCaps, "list-cap", "capacity of a list-shaped type, TYPE=N (repeatable)")
	exhaustive := fs.Int("exhaustive", 65536, "enumerate input spaces up to this size")
	sampled := fs.Int("sampled", 4096, "vectors per root when the space is larger")
	seed := fs.Uint64("seed", 1, "sampling seed")
	vecFile := fs.String("vectors", "", "harness, kernel-check: existing vector file")
	observed := fs.String("observed", "", "kernel-check: outputs printed by the compiled C")
	maxCases := fs.Int("max-cases", 65536, "kernel-check: largest root to check in the kernel")
	fs.Parse(args)
	if *irPath == "" || *out == "" || *base == "" {
		usage()
	}
	p, err := ir.Load(*irPath)
	if err != nil {
		return err
	}
	m, err := emitc.Build(p, emitc.Options{ListCaps: listCaps})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	write := func(name string, data []byte) error {
		return os.WriteFile(filepath.Join(*out, name), data, 0o644)
	}
	switch cmd {
	case "emit":
		o, err := m.Emit(*base)
		if err != nil {
			return err
		}
		if err := write(*base+".h", o.Header); err != nil {
			return err
		}
		return write(*base+".c", o.Source)
	case "vectors":
		r, err := vectors.Generate(m, *base+".h", vectors.Options{Exhaustive: *exhaustive, Sampled: *sampled, Seed: *seed})
		if err != nil {
			return err
		}
		var rep strings.Builder
		for _, x := range r.Report {
			mode := "sampled"
			if x.Exhaustive {
				mode = "exhaustive"
			}
			fmt.Fprintf(&rep, "%s\t%s\tspace=%s\tvectors=%d\n", x.Root, mode, x.Space, x.Vectors)
		}
		for name, data := range map[string][]byte{"vectors.txt": r.Vectors, "harness.c": r.Harness, "Oracle.lean": r.Oracle, "coverage.tsv": []byte(rep.String())} {
			if err := write(name, data); err != nil {
				return err
			}
		}
		return nil
	case "kernel-check":
		vec, err := os.ReadFile(*vecFile)
		if err != nil {
			return err
		}
		obs, err := os.ReadFile(*observed)
		if err != nil {
			return err
		}
		lean, report, err := vectors.KernelCheck(m, vec, obs, *maxCases)
		if err != nil {
			return err
		}
		if err := write("KernelCheck.lean", lean); err != nil {
			return err
		}
		return write("kernel-check.tsv", []byte(strings.Join(report, "\n")+"\n"))
	case "harness":
		data, err := os.ReadFile(*vecFile)
		if err != nil {
			return err
		}
		return write("harness.c", vectors.Harness(m, *base+".h", data))
	}
	usage()
	return nil
}
