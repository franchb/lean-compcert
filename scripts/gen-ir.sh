#!/usr/bin/env bash
# Regenerate the lean-go IR and validation report of one example.
# Usage: scripts/gen-ir.sh EXAMPLE   (needs lean-go and Lean 4.36.0 on PATH)
set -euo pipefail
ex=$1
dir=examples/$ex
# shellcheck disable=SC1091
. "$dir/example.env"
mkdir -p "$dir/ir"
case "$IR_FROM" in
lean-go)
  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT
  roots=()
  for r in $ROOTS; do roots+=(--root "$r"); done
  ${LEAN_GO:-lean-go} generate --source-dir "$dir/source" --module "$MODULE" "${roots[@]}" \
    --out "$work/go" --ir-output "$work/$BASE.ir.json" --validate require
  cp "$work/$BASE.ir.json" "$dir/ir/$BASE.ir.json"
  cp "$work/$BASE.validation.json" "$dir/ir/$BASE.validation.json"
  ;;
lean-go-fsm:*)
  src=.lake/packages/lean-go-fsm/${IR_FROM#lean-go-fsm:}
  cp "$src.ir.json" "$dir/ir/$BASE.ir.json"
  cp "$src.validation.json" "$dir/ir/$BASE.validation.json"
  ;;
*) echo "unknown IR_FROM $IR_FROM" >&2; exit 1 ;;
esac
