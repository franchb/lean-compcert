#!/usr/bin/env bash
# Approach A: compile Lean's own C output (lake build writes it under
# .lake/build/ir) with CompCert, and record exactly what breaks.
# Exits nonzero if a finding changes, so CI notices a new Lean or CompCert.
set -uo pipefail
cd "$(dirname "$0")/.."
CCOMP=${CCOMP:-ccomp}
CC=${CC:-cc}
W=${WORK:-work}/approach-a
mkdir -p "$W"
P=$(lean --print-prefix)
INC=$P/include
IR=.lake/build/ir
FSM_IR=.lake/packages/lean-go-fsm/.lake/build/ir
lake build Clamp Turnstile Arith Connection > /dev/null || exit 1
status=0
expect() { # expect NAME ok|fail PATTERN -- command...
  local name=$1 want=$2 pat=$3; shift 4
  "$@" > "$W/$name.log" 2>&1; local rc=$?
  local got=ok; [ $rc -ne 0 ] && got=fail
  if [ "$got" = "$want" ] && { [ -z "$pat" ] || grep -q -- "$pat" "$W/$name.log"; }; then
    printf '%-34s %-5s as expected %s\n' "$name" "$got" "${pat:+(\"$pat\")}"
  else
    printf '%-34s %-5s UNEXPECTED (wanted %s %s)\n' "$name" "$got" "$want" "$pat"; status=1
    sed 's/^/    /' "$W/$name.log" | head -5
  fi
}
echo "== A1: real lean.h"
expect clamp-real-lean.h fail "_Atomic" -- $CCOMP -c -I"$INC" $IR/Clamp.c -o "$W/x.o"
echo "== A2: lean.h with the non-atomic <stdatomic.h> shim"
S=approach-a/shim
expect clamp-bounds-shim ok "" -- $CCOMP -c -I$S -I"$INC" $IR/Clamp/Bounds.c -o "$W/Bounds.o"
expect clamp-shim ok "" -- $CCOMP -c -I$S -I"$INC" $IR/Clamp.c -o "$W/Clamp.o"
expect arith-shim ok "" -- $CCOMP -c -I$S -I"$INC" $IR/Arith.c -o "$W/Arith.o"
expect turnstile-shim fail "not a compile-time constant" -- $CCOMP -c -I$S -I"$INC" $IR/Turnstile.c -o "$W/x.o"
expect connection-shim fail "Ill-formed initializer" -- $CCOMP -c -I$S -I"$INC" $FSM_IR/Connection.c -o "$W/x.o"
echo "== A3: runtime symbols the CompCert objects still need"
for o in Clamp Arith; do
  printf '%-34s %s\n' "$o.o undefined" "$(nm -u "$W/$o.o" | awk '{print $2}' | tr '\n' ' ')"
done
echo "== A4: differential run, CompCert objects linked with libleanshared"
for ex in clamp arith; do
  awk '{for (i = 1; i <= NF; i++) printf "%sULL,", $i; print ""}' examples/$ex/test/vectors.txt > "$W/vectors.inc"
  lake env lean --run examples/$ex/test/Oracle.lean examples/$ex/test/vectors.txt > "$W/$ex-lean.txt"
  objs=("$W/Arith.o"); [ $ex = clamp ] && objs=("$W/Clamp.o" "$W/Bounds.o")
  $CC -O2 -I"$W" -c approach-a/driver_$ex.c -o "$W/driver_$ex.o" &&
    $CC "$W/driver_$ex.o" "${objs[@]}" -L"$P/lib/lean" -lleanshared -Wl,-rpath,"$P/lib/lean" -o "$W/$ex-a" &&
    "$W/$ex-a" > "$W/$ex-a.txt"
  if cmp -s "$W/$ex-lean.txt" "$W/$ex-a.txt"; then
    printf '%-34s %s\n' "$ex (Lean C + ccomp)" "$(wc -l < "$W/$ex-a.txt") vectors match Lean"
  else
    printf '%-34s MISMATCH\n' "$ex (Lean C + ccomp)"; status=1
  fi
done
echo "== A5: CompCert interpreter on Lean's arith C (first 300 vectors)"
head -n 300 examples/arith/test/vectors.txt | awk '{for (i = 1; i <= NF; i++) printf "%sULL,", $i; print ""}' > "$W/vectors.inc"
printf '#include "%s"\n#include "%s"\n' "$PWD/$IR/Arith.c" "$PWD/approach-a/driver_arith.c" > "$W/interp.c"
head -n 300 "$W/arith-lean.txt" > "$W/interp-expected.txt"
$CCOMP -quiet -I$S -I"$INC" -I"$W" -interp "$W/interp.c" > "$W/interp.txt" 2> "$W/interp.log"
if cmp -s "$W/interp-expected.txt" "$W/interp.txt"; then
  printf '%-34s %s\n' "arith (ccomp -interp)" "300 vectors match Lean, no undefined behaviour"
else
  printf '%-34s MISMATCH\n' "arith (ccomp -interp)"; status=1
fi
exit $status
