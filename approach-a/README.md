# Approach A: CompCert on Lean's own C

Lean 4.36.0 already compiles every module to C (`lake build` writes it to
`.lake/build/ir/*.c`). `approach-a/run.sh` (also `make approach-a`) tries to
compile that C with CompCert 3.18 and records each finding; it exits nonzero
when a finding changes.

| Step | Result |
|------|--------|
| A1 Lean C with the real `lean.h` | **Fails.** `lean.h` includes `<stdatomic.h>`; CompCert does not support C11 `_Atomic`. |
| A2 With a 12-line non-atomic `<stdatomic.h>` shim (`approach-a/shim`) | `Clamp`, `Clamp.Bounds`, `Arith` (scalar-only) **compile**. `Turnstile` **fails**: Lean emits its constant `Output` structures as static heap-shaped objects initialised with `LEAN_SCALAR_PTR_LITERAL`, which is not a constant expression for CompCert. `Connection` (lean-go-fsm) **fails**: Lean emits `.m_objs = {}`, an empty initializer (GNU/C23), for closures and arrays. |
| A3 What the CompCert objects still need | Even the scalar modules reference the runtime: `lean_alloc_small_object_core`, `lean_dec_ref_cold`, `lean_initialize_runtime_module`, `initialize_Init`, `lean_notify_assert` (from the boxed wrappers and the module initialiser). |
| A4 Linked with `libleanshared` and run on the Approach B vectors | Clamp 2,601/2,601 and Arith 74,956/74,956 results match Lean. |
| A5 `ccomp -interp` on Lean's Arith C | 300 vectors match, no undefined behaviour. (Lean's `lean.h` is careful here: `lean_uint16_mul` is `1U*a1*a2`, which avoids `int` promotion overflow.) |

## What this means

- **Scalar-only functions work with a small shim.** Their bodies use only
  `static inline` helpers from `lean.h` that are plain unsigned C, so
  CompCert compiles them, and the unboxed entry points
  (`lp_<pkg>_Arith_mul16(uint16_t, uint16_t)`) compute the right results.
- **But the guarantee does not reach the binary in practice.** The objects
  must be linked with Lean's runtime (`libleanshared`, compiled by clang, not
  verified), the shim makes reference counting non-atomic (wrong as soon as
  an object is shared between threads), and initialisation runs runtime code.
- **Anything with a structure, list or closure fails to compile**, because
  Lean's C represents those values as runtime objects with GNU-style static
  initialisers. Making that compile means rewriting Lean's object model, which
  is what Approach B avoids by starting from the lean-go IR instead.
