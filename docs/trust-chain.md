# Trust chain

What has to be correct for the machine code to compute what the Lean theorems
are about, link by link. **Proved** means a machine-checked proof covers the
link for all inputs. **Checked** means a test or kernel computation covers it,
for the inputs it names. **Trusted** means nothing here checks it.

| # | Link | Status | How |
|---|------|--------|-----|
| 1 | Theorems about the Lean source functions | **Proved** (Lean kernel) | `lake build`; `scripts/CheckProofs.lean` pins each theorem to its independently written contract and rejects any axiom beyond `propext`, `Classical.choice`, `Quot.sound` (so no `sorry`, `native_decide`, `bv_decide`) |
| 2 | Lean source → lean-go IR | **Proved**, partial correctness (Lean kernel) | lean-go `--validate require`: for every function `Callable.Rel Eq (evalBody …) spec`, for every root "if the IR program returns, it returns the encoded source result". Termination of the IR is not proved; the report records non-vacuity witnesses. `scripts/check-validation.sh` requires a complete report whose `ir_sha256` is the tracked IR file |
| 3 | lean-go IR → C (`internal/emitc`, this repo) | **Trusted, tested**; for finite-domain roots **checked on every input** | Not verified. Mitigated by: a strict decoder for exactly `lean-go-ir/v25`; a type and exhaustiveness checker; per-primitive tests against an independent model of Lean's `UInt*` semantics on edge values, run with UBSan and with CompCert; differential tests (link 4–5). For roots whose whole input space is enumerated (Turnstile, Connection, `Arith.mix8`), the Lean kernel checks the CompCert binary's outputs against the Lean function on every input (`KernelCheck.lean`, `decide +kernel`) |
| 4 | C source → CompCert C AST (preprocessor `gcc -E`, lexer, elaboration) | **Trusted** | CompCert's front end before the CompCert C AST is not covered by its proof. Indirectly checked: `ccomp -interp` executes the elaborated AST, and must print Lean's results |
| 5 | CompCert C semantics: the program has no undefined behaviour | **Checked** on the test vectors; argued for all inputs | `ccomp -interp` runs every vector under CompCert's reference semantics and stops on undefined behaviour. The emitter is designed so no operation can be undefined: arithmetic in `uint64_t` then truncated (no `int` promotion overflow), guarded `/` and `%`, shift counts reduced modulo the width, no pointers except `const T *` to locals and `lc_out`, bounded loops with indices `< len ≤ capacity` |
| 6 | CompCert C AST → x86-64 assembly AST | **Proved** (CompCert, in Rocq) | CompCert's semantic preservation theorem: for a program without undefined behaviour, every behaviour of the compiled program is a behaviour of the source. Strict flags (`-fno-struct-passing -fno-vararg-calls -fno-unprototyped -fno-longdouble -fno-packed-structs -fno-inline-asm`) show the emitted C needs none of CompCert's unverified language extensions |
| 7 | Assembly AST → text, assembler, linker | **Trusted** | CompCert prints assembly (`PrintAsm`, unverified); GNU `as` and `ld` are trusted |
| 8 | The x86-64 model in CompCert matches the CPU; the ABI used when other code calls in | **Trusted** | Calling-convention conformance with gcc/Go/etc. is not proved |
| 9 | The harness (reading vectors, printing results), libc `printf` | **Trusted** (test infrastructure only) | Not part of the generated library. The kernel check compares the harness's printed output, so a harness bug that hides a wrong result would have to print the right answer for every input |

## What is gained over Go

lean-go (links 1–2 identical) ends with: IR → Go printer (trusted), Go compiler
(trusted, unverified), Go runtime (trusted). Here:

- **The compiler's optimiser and code generator leave the trusted base (link 6).** The Go compiler,
  its SSA optimiser and register allocator are replaced by a compiler with a
  machine-checked correctness proof from C semantics to assembly.
- **No runtime.** The generated C has no allocator, no GC, no scheduler, no
  stack growth checks; the code is a straight-line `if`/`goto` program over
  locals. lean-go's native Go still links the Go runtime.
- **A precise semantic target.** "No undefined behaviour" is a checkable
  property under CompCert's own reference interpreter, and it is the
  hypothesis of CompCert's theorem. Go has no equivalent formal semantics.
- **Whole-input-space evidence for finite machines.** For FSM steps over
  enums, the Lean kernel itself checks the compiled binary's outputs on all
  inputs. Combined with links 5–6 for those inputs, the emitter (link 3) is no
  longer trusted for those functions on this build.

What is **not** gained: the printer (link 3) is still unverified for
infinite input spaces (`UInt64`), the front end (link 4), the assembler and
linker (link 7), and the ABI (link 8) are still trusted. Nothing proves
termination. Lists are bounded (see README), which Lean lists are not.

## How the remaining gap could be closed

- **Verify the printer.** State the IR semantics (already in lean-go
  `producer/LeanGo/Validate`) and a Clight semantics in the same logic, and
  prove the printer correct; or translation-validate each output by
  exporting CompCert's Clight (`clightgen`) and proving equivalence in Rocq
  with VST. Both are research-sized.
- **Shrink link 4** by handing CompCert an AST instead of C text. That needs
  a CompCert driver change; the C printed here is already a small subset
  (locals, assignments, `if`, `goto`, `for`, struct field access).
- **Shrink link 7** with an assembly/object validator: AbsInt sells one for
  CompCert (Valex, fed by `ccomp -sdump`), or compare the object code with an
  independent disassembler.
