#!/usr/bin/env bash
# Differential test of one example. Every run must print exactly what the
# Lean oracle prints for the same vectors:
#   1. the binary built by CompCert (ccomp) from the emitted C;
#   2. CompCert's reference interpreter (ccomp -interp), which executes the
#      CompCert C semantics that its correctness theorem is stated against
#      and stops on undefined behaviour (on a strided sample of the vectors);
#   3. gcc/clang with UBSan and ASan, as an independent compiler.
set -euo pipefail
: "${EX:?}" "${WORK:=work}" "${CCOMP:=ccomp}" "${CCOMPFLAGS:=-O -std=c99}" "${CC:=cc}"
: "${INTERP_LINES:=1000000}"
: "${GCCFLAGS:=-std=c99 -pedantic -Wall -Wextra -Werror -O2 -fsanitize=undefined,address -fno-sanitize-recover=all}"
dir=examples/$EX
# shellcheck disable=SC1091
. "$dir/example.env"
w=$WORK/$EX
mkdir -p "$w"
caps=()
for c in $LIST_CAPS; do caps+=(-list-cap "$c"); done

lake env lean --run "$dir/test/Oracle.lean" "$dir/test/vectors.txt" > "$w/lean.txt"
n=$(wc -l < "$w/lean.txt")
[ "$n" -eq "$(wc -l < "$dir/test/vectors.txt")" ] || { echo "$EX: oracle printed $n lines" >&2; exit 1; }

report() { printf '%-11s %-32s %s\n' "$EX" "$1" "$2"; }

# 0. The emitted C alone compiles with every CompCert language extension
#    that is not part of its verified front end turned off.
STRICT="-O -std=c99 -Wall -Werror -fno-struct-passing -fno-vararg-calls -fno-unprototyped -fno-longdouble -fno-packed-structs -fno-inline-asm"
# shellcheck disable=SC2086
$CCOMP $STRICT -c "$dir/c/$BASE.c" -o "$w/$BASE.o"
$CCOMP -O -S "$dir/c/$BASE.c" -o "$w/$BASE.s"
report "ccomp strict subset" "$BASE.c compiles; assembly in $w/$BASE.s"

# 1. CompCert native binary.
# shellcheck disable=SC2086
$CCOMP $CCOMPFLAGS -I "$dir/c" "$dir/test/harness.c" "$dir/c/$BASE.c" -o "$w/ccomp.bin"
"$w/ccomp.bin" > "$w/ccomp.txt"
cmp -s "$w/lean.txt" "$w/ccomp.txt" || { diff "$w/lean.txt" "$w/ccomp.txt" | head; exit 1; }
report "ccomp $CCOMPFLAGS" "$n/$n vectors match Lean"

# 2. CompCert reference interpreter on a strided sample.
stride=$(( (n + INTERP_LINES - 1) / INTERP_LINES ))
awk -v s="$stride" 'NR % s == 1 || s == 1' "$dir/test/vectors.txt" > "$w/interp-vectors.txt"
awk -v s="$stride" 'NR % s == 1 || s == 1' "$w/lean.txt" > "$w/interp-expected.txt"
${LCC:-bin/lcc} harness -ir "$dir/ir/$BASE.ir.json" -out "$w/interp" -base "$BASE" -vectors "$w/interp-vectors.txt" "${caps[@]}"
printf '#include "harness.c"\n#include "%s.c"\n' "$BASE" > "$w/interp/all.c"
cp "$dir/c/$BASE.c" "$dir/c/$BASE.h" "$w/interp/"
$CCOMP -std=c99 -quiet -interp "$w/interp/all.c" > "$w/interp.txt"
cmp -s "$w/interp-expected.txt" "$w/interp.txt" || { diff "$w/interp-expected.txt" "$w/interp.txt" | head; exit 1; }
report "ccomp -interp (no UB)" "$(wc -l < "$w/interp.txt")/$n vectors match Lean"

# 3. An independent compiler with sanitizers.
if command -v "$CC" > /dev/null; then
  # shellcheck disable=SC2086
  $CC $GCCFLAGS -I "$dir/c" "$dir/test/harness.c" "$dir/c/$BASE.c" -o "$w/cc.bin"
  "$w/cc.bin" > "$w/cc.txt"
  cmp -s "$w/lean.txt" "$w/cc.txt" || { diff "$w/lean.txt" "$w/cc.txt" | head; exit 1; }
  report "$CC +UBSan/ASan" "$n/$n vectors match Lean"
fi

# 4. For every root whose input space was enumerated completely, the Lean
#    kernel checks the CompCert binary's printed outputs against the Lean
#    function itself (decide +kernel), independently of the Lean compiler
#    and interpreter used by the oracle above.
${LCC:-bin/lcc} kernel-check -ir "$dir/ir/$BASE.ir.json" -out "$w/kernel" -base "$BASE" \
  -vectors "$dir/test/vectors.txt" -observed "$w/ccomp.txt" "${caps[@]}"
if grep -q "kernel-checked" "$w/kernel/kernel-check.tsv"; then
  lake env lean -M 4096 "$w/kernel/KernelCheck.lean"
  while IFS=$'\t' read -r root what; do
    report "kernel: $root" "$what"
  done < <(grep "kernel-checked" "$w/kernel/kernel-check.tsv")
fi
