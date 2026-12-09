#!/usr/bin/env bash
# Print one example's IR as C and generate its differential tests.
# Usage: scripts/gen-c.sh EXAMPLE [OUTROOT]   (OUTROOT defaults to examples)
set -euo pipefail
ex=$1
root=${2:-examples}
dir=examples/$ex
# shellcheck disable=SC1091
. "$dir/example.env"
caps=()
for c in $LIST_CAPS; do caps+=(-list-cap "$c"); done
lcc=${LCC:-bin/lcc}
"$lcc" emit -ir "$dir/ir/$BASE.ir.json" -out "$root/$ex/c" -base "$BASE" "${caps[@]}"
"$lcc" vectors -ir "$dir/ir/$BASE.ir.json" -out "$root/$ex/test" -base "$BASE" "${caps[@]}"
