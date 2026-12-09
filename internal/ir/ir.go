// Package ir decodes the lean-go producer IR (schema lean-go-ir/v25).
//
// The IR is produced and translation-validated by lean-go
// (https://github.com/franchb/lean-go). This package re-declares the subset
// of the schema that the C emitter reads; it does not depend on lean-go's
// internal packages. Decoding rejects unknown fields so a schema change is
// noticed instead of silently ignored.
package ir

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
)

// Schema is the only IR schema this emitter accepts.
const Schema = "lean-go-ir/v25"

type Param struct {
	ID   int    `json:"id"`
	Type string `json:"type"`
}

type Constructor struct {
	Name   string   `json:"name"`
	Tag    int      `json:"tag"`
	Fields []string `json:"fields"`
}

type TypeDecl struct {
	Name         string        `json:"name"`
	Constructors []Constructor `json:"constructors"`
}

type Value struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Args []int  `json:"args"`
}

type Alt struct {
	Constructor string  `json:"constructor"`
	Params      []Param `json:"params"`
	Body        *Code   `json:"body"`
}

type Join struct {
	ID     int     `json:"id"`
	Params []Param `json:"params"`
	Body   *Code   `json:"body"`
}

type Code struct {
	Op     string `json:"op"`
	Bind   *Param `json:"bind,omitempty"`
	Value  *Value `json:"value,omitempty"`
	Next   *Code  `json:"next,omitempty"`
	Var    int    `json:"var,omitempty"`
	Type   string `json:"type,omitempty"`
	Result string `json:"result,omitempty"`
	Alts   []Alt  `json:"alts,omitempty"`
	Join   *Join  `json:"join,omitempty"`
	Target int    `json:"target,omitempty"`
	Args   []int  `json:"args,omitempty"`
}

type Function struct {
	Name   string  `json:"name"`
	Params []Param `json:"params"`
	Result string  `json:"result"`
	Body   *Code   `json:"body"`
}

// API carries presentation names: source parameter names per root and field
// names per structure. They never change runtime shapes.
type API struct {
	Parameters map[string][]string `json:"parameters"`
	Records    map[string][]string `json:"records"`
}

type Program struct {
	Schema      string            `json:"schema"`
	Profile     string            `json:"profile"`
	Stage       string            `json:"stage"`
	LeanVersion string            `json:"lean_version"`
	LeanCommit  string            `json:"lean_commit"`
	Module      string            `json:"module"`
	Roots       []string          `json:"roots"`
	Features    []string          `json:"features"`
	Inputs      map[string]string `json:"inputs"`
	Types       []TypeDecl        `json:"types"`
	Claims      json.RawMessage   `json:"claims"`
	Rewrites    json.RawMessage   `json:"rewrites"`
	Provenance  json.RawMessage   `json:"provenance"`
	Functions   []Function        `json:"functions"`
	API         API               `json:"api"`

	// SHA256 is the hex SHA-256 of the file bytes; it is not part of the JSON.
	SHA256 string `json:"-"`
}

// Load reads and decodes an IR file.
func Load(path string) (*Program, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Decode(data)
}

// Decode decodes IR bytes strictly.
func Decode(data []byte) (*Program, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var p Program
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("decode IR: %w", err)
	}
	if dec.More() {
		return nil, fmt.Errorf("decode IR: trailing data")
	}
	if p.Schema != Schema {
		return nil, fmt.Errorf("IR schema %q: only %s is supported", p.Schema, Schema)
	}
	if p.Stage != "pure-mono" {
		return nil, fmt.Errorf("IR stage %q: only pure-mono is supported", p.Stage)
	}
	sum := sha256.Sum256(data)
	p.SHA256 = hex.EncodeToString(sum[:])
	return &p, nil
}
