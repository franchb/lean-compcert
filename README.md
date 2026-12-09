# lean-compcert

An experiment: carry the guarantee of Lean 4 proofs down to machine code by
printing the proved functions as plain C99 and compiling that C with
[CompCert](https://compcert.org), the C compiler whose translation from C
semantics to assembly is proved correct in Rocq (Coq).

```
Lean source + theorems ──(lean-go, translation-validated)──▶ lean-go IR
   ──(lcc, this repo, unverified)──▶ C99, no heap, no runtime
   ──(CompCert, verified)──▶ x86-64 assembly ──(as, ld: trusted)──▶ binary
```

It reuses [lean-go](https://github.com/franchb/lean-go)'s validated IR (the
same IR lean-go prints as Go) and runs on examples from lean-go and
[lean-go-fsm](https://github.com/franchb/lean-go-fsm), including the real
Connection statechart's `stepResult`.

**Status: research prototype.** Read [the trust chain](docs/trust-chain.md)
before relying on any claim below. The C printer is *not* verified.

## What works end to end

`make check` on Debian 13 / x86-64 with Lean 4.36.0 and CompCert 3.18:

| Example | Roots | Vectors | CompCert binary | `ccomp -interp` (no UB) | gcc + UBSan/ASan | Lean kernel check of the binary's output |
|---|---|---|---|---|---|---|
| `clamp` (from lean-go) | `Clamp.clamp` | 2,601 sampled | match | match | match | — (UInt64 space) |
| `turnstile` | `step`, `initial` | 13, all inputs | match | match | match | all 13 inputs |
| `arith` | `satAdd`, `mul16`, `mulHi16`, `mix8`, `divMod` | 74,956 (all 65,536 for `mix8`) | match | match | match | `mix8`: all 65,536 inputs |
| `connection` (lean-go-fsm) | `stepResult`, `enabled`, `enabledEvents`, `inState`, `initialState` | 109, all inputs | match | match | match | all 109 inputs |

For every example:

1. `lake build` builds the sources and proofs; `scripts/CheckProofs.lean`
   checks each theorem against its separately written contract and rejects
   non-standard axioms (no `sorry`, `native_decide`, `bv_decide`).
2. lean-go extracts the IR with `--validate require` (kernel-checked: the IR
   agrees with the Lean source functions); the report must be complete and
   name the tracked IR's SHA-256. The `clamp` IR is byte-identical to
   lean-go's own `examples/proofs/clamp/clamp.ir.json`.
3. `lcc emit` prints the IR as C99; the C compiles with CompCert with all of
   its unverified language extensions turned off.
4. `lcc vectors` generates inputs (complete when the input space is at most
   65,536, otherwise edge values plus seeded random ones), a C harness and a
   Lean oracle. The CompCert binary, CompCert's reference interpreter, and
   gcc with sanitizers must all print exactly what Lean prints.
5. `lcc kernel-check` turns the binary's printed outputs into Lean theorems
   (`decide +kernel`). For finite input spaces this is a kernel-checked
   statement that the compiled code returned the Lean result on every input.

The arithmetic example targets the places where a naive Lean→C printer goes
wrong: `uint16_t * uint16_t` overflows `int` after promotion, shifts by the
width or more are undefined, and `x / 0`, `x % 0` are undefined in C but
defined in Lean (`0` and `x`). A mutation that drops the widening in `mul`
is caught by the primitive tests.

## The C that is printed

From `examples/turnstile`, abridged:

```c
typedef uint8_t Turnstile_State;
enum { Turnstile_State_locked = 0, Turnstile_State_unlocked = 1, Turnstile_State_alarm = 2 };
typedef struct { Turnstile_State state; Turnstile_Action action; } Turnstile_Output;

void Turnstile_step(Turnstile_Output *lc_out, Turnstile_State v1, Turnstile_Event v2);
```

Rules of the subset:

- `UInt8..UInt64` → `uintN_t`; `Bool` and field-less inductives → `uint8_t`
  tags; single-constructor structures → `struct`; other non-recursive
  inductives → tagged `struct`.
- List-shaped recursive types (`nil | cons elem self`) → a bounded
  `struct { len; overflow; items[N] }`, with `N` given per type
  (`-list-cap Connection.Actions=8`). A cons past `N` sets `overflow`, and
  the result no longer represents the Lean value; the tests require that it
  never happens on any input. Other recursive types are rejected.
- Recursive functions are rejected (no stack-depth model).
- Structs are never passed or returned by value across calls (out-pointer
  and `const T *`), so CompCert's unverified `-fstruct-passing` is not needed.
- Every operation is defined for every input: arithmetic is done in
  `uint64_t` and truncated, `/` and `%` are guarded, shift counts are reduced
  modulo the width, joins are `goto` to a label, `cases` is an `if`/`else`
  chain over all constructors.

## Approach A: Lean's own C

Lean already emits C. With a 12-line non-atomic `<stdatomic.h>` shim, CompCert
compiles Lean's C for scalar-only modules and the results match, but the
objects still need Lean's (unverified, clang-built) runtime, the shim breaks
thread safety, and modules with structures, lists or closures do not compile
at all. Details: [approach-a/README.md](approach-a/README.md).

## Layout

| Path | What |
|---|---|
| `cmd/lcc`, `internal/` | the IR decoder, C printer, vector/harness/oracle and kernel-check generators (Go) |
| `examples/<ex>/source`, `proof` | Lean sources, contracts, proofs |
| `examples/<ex>/ir` | lean-go IR and its translation-validation report |
| `examples/<ex>/c` | generated C (tracked; `make generated-check` rejects drift) |
| `examples/<ex>/test` | generated vectors, C harness, Lean oracle, coverage |
| `approach-a/` | the Lean-C experiment |
| `docs/trust-chain.md` | what is proved, checked and trusted |
| `opam/lean-compcert.export` | the pinned opam switch |

## Setup

Needs Go 1.27.4, Lean/Lake 4.36.0 (`lean-toolchain`), a C compiler, opam.

```sh
scripts/setup-compcert.sh       # opam switch "lean-compcert": OCaml 4.14.2, Rocq 9.2.0, CompCert 3.18
eval "$(opam env --switch=lean-compcert)"
make check                      # go-test, lean, generated-check, diff
make approach-a
go install github.com/franchb/lean-go/cmd/lean-go@f4e933ac6c60789dfa92b8ff410d8faab7a352a1
make ir                         # regenerate the IR with lean-go; must not change it
```

Building CompCert's proofs takes about 25 minutes and ~2 GB of memory on two
cores. Note: the opam package `coq-compcert.3.18` (tarball
`AbsInt/CompCert v3.18`, sha256 `564b312b…cc60c1cf0`) prints
`version 3.17` from `ccomp -version`, because that release's `VERSION` file
was not bumped.

## CompCert licence

CompCert is **not** included in this repository and is **not** covered by its
licence. It is installed from opam and is distributed by INRIA and AbsInt
under the **INRIA Non-Commercial License Agreement**, which permits
educational, research and evaluation use only and prohibits commercial use;
commercial use requires a Software Usage Agreement from AbsInt. Some of its
files (`lib/`, `common/`, `cparser/`, parts of `cfrontend/`, and others listed
in its `LICENSE`) are dual-licensed under the GNU LGPL 2.1+, but the verified
compiler as a whole is not usable commercially without AbsInt's licence. Using
binaries compiled by CompCert in a product is therefore a licensing question
to settle with AbsInt first.

The code in this repository is Apache-2.0 (see `LICENSE` and `NOTICE`).
