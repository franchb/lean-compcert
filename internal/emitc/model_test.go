package emitc

import (
	"strings"
	"testing"

	"github.com/franchb/lean-compcert/internal/ir"
)

const base = `{"api":{"parameters":{},"records":{}},"claims":[],"features":[],"inputs":{},"lean_commit":"x","lean_version":"4.36.0","module":"M","profile":"pure-module/v22","provenance":[],"rewrites":[],"schema":"lean-go-ir/v25","stage":"pure-mono",`

func build(t *testing.T, body string, opt Options) error {
	t.Helper()
	p, err := ir.Decode([]byte(base + body + "}"))
	if err != nil {
		return err
	}
	_, err = Build(p, opt)
	return err
}

func TestRejections(t *testing.T) {
	id := `"functions":[{"name":"M.f","params":[{"id":1,"type":"UInt8"}],"result":"UInt8","body":{"op":"return","var":1}}]`
	cases := map[string]struct {
		body string
		opt  Options
		want string
	}{
		"ok":                 {`"roots":["M.f"],"types":[],` + id, Options{}, ""},
		"recursion":          {`"roots":["M.f"],"types":[],"functions":[{"name":"M.f","params":[{"id":1,"type":"UInt8"}],"result":"UInt8","body":{"op":"let","bind":{"id":2,"type":"UInt8"},"value":{"kind":"call","name":"M.f","args":[1]},"next":{"op":"return","var":2}}}]`, Options{}, "recursive"},
		"tree":               {`"roots":["M.f"],"types":[{"name":"M.T","constructors":[{"name":"M.T.leaf","tag":0,"fields":[]},{"name":"M.T.node","tag":1,"fields":["M.T","M.T"]}]}],` + id, Options{}, "not list-shaped"},
		"list without cap":   {`"roots":["M.f"],"types":[{"name":"M.L","constructors":[{"name":"M.L.nil","tag":0,"fields":[]},{"name":"M.L.cons","tag":1,"fields":["UInt8","M.L"]}]}],` + id, Options{}, "needs a capacity"},
		"list with cap":      {`"roots":["M.f"],"types":[{"name":"M.L","constructors":[{"name":"M.L.nil","tag":0,"fields":[]},{"name":"M.L.cons","tag":1,"fields":["UInt8","M.L"]}]}],` + id, Options{ListCaps: map[string]int{"M.L": 4}}, ""},
		"unknown primitive":  {`"roots":["M.f"],"types":[],"functions":[{"name":"M.f","params":[{"id":1,"type":"UInt8"}],"result":"UInt8","body":{"op":"let","bind":{"id":2,"type":"UInt8"},"value":{"kind":"primitive","name":"UInt8.log2","args":[1]},"next":{"op":"return","var":2}}}]`, Options{}, "unsupported primitive"},
		"non-exhaustive":     {`"roots":["M.f"],"types":[{"name":"Bool","constructors":[{"name":"Bool.false","tag":0,"fields":[]},{"name":"Bool.true","tag":1,"fields":[]}]}],"functions":[{"name":"M.f","params":[{"id":1,"type":"Bool"}],"result":"Bool","body":{"op":"cases","var":1,"type":"Bool","result":"Bool","alts":[{"constructor":"Bool.true","params":[],"body":{"op":"return","var":1}}]}}]`, Options{}, "not exhaustive"},
		"ill-typed return":   {`"roots":["M.f"],"types":[],"functions":[{"name":"M.f","params":[{"id":1,"type":"UInt8"}],"result":"UInt16","body":{"op":"return","var":1}}]`, Options{}, "want UInt16"},
		"undefined variable": {`"roots":["M.f"],"types":[],"functions":[{"name":"M.f","params":[{"id":1,"type":"UInt8"}],"result":"UInt8","body":{"op":"return","var":9}}]`, Options{}, "not defined"},
		"unknown field":      {`"roots":["M.f"],"types":[],"extra":1,` + id, Options{}, "unknown field"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			err := build(t, c.body, c.opt)
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
				t.Fatalf("error %v, want %q", err, c.want)
			}
		})
	}
}

func TestSchemaPinned(t *testing.T) {
	_, err := ir.Decode([]byte(strings.Replace(base, "lean-go-ir/v25", "lean-go-ir/v24", 1) + `"roots":[],"types":[],"functions":[]}`))
	if err == nil || !strings.Contains(err.Error(), "only lean-go-ir/v25") {
		t.Fatalf("got %v", err)
	}
}
