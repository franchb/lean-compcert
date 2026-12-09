#!/usr/bin/env bash
# Create the pinned opam switch "lean-compcert" with CompCert.
#
# Package versions are fixed by opam/lean-compcert.export (CompCert 3.18 from
# the coq-released repository, Rocq 9.2.0, OCaml 4.14.2). The repositories
# themselves are not pinned to a commit; if a version disappears from them,
# the import fails instead of silently picking another one.
#
# Building CompCert's proofs takes about 25 minutes on 2 cores and ~2 GB RAM.
# Set OPAMROOT to keep the switch outside ~/.opam, and JOBS for parallelism.
set -euo pipefail
JOBS=${JOBS:-2}
SWITCH=${SWITCH:-lean-compcert}
export OPAMYES=1
if [ ! -d "${OPAMROOT:-$HOME/.opam}" ]; then
  opam init --bare --disable-sandboxing -n
fi
if ! opam switch list --short | grep -qx "$SWITCH"; then
  opam switch create "$SWITCH" ocaml-base-compiler.4.14.2 --no-switch -j"$JOBS"
fi
opam repo add coq-released https://coq.inria.fr/opam/released --switch="$SWITCH" 2>/dev/null || true
opam switch import opam/lean-compcert.export --switch="$SWITCH" -j"$JOBS"
eval "$(opam env --switch="$SWITCH" --set-switch)"
ccomp -version
