#!/usr/bin/env bash
# Require that an example's IR was fully translation-validated by lean-go and
# that the report is about exactly this IR file.
set -euo pipefail
ex=$1
dir=examples/$ex
# shellcheck disable=SC1091
. "$dir/example.env"
python3 - "$dir/ir/$BASE.ir.json" "$dir/ir/$BASE.validation.json" <<'PY'
import hashlib, json, sys
ir, rep = sys.argv[1], sys.argv[2]
r = json.load(open(rep))
digest = hashlib.sha256(open(ir, "rb").read()).hexdigest()
s = r["summary"]
ok = (r["status"] == "completed" and r["ir_sha256"] == digest
      and s["proved"] == s["functions"] and s["failed"] == 0 and s["not_attempted"] == 0
      and s["roots_proved"] == s["roots"] and s["roots_witnessed"] == s["roots"])
print(f"{ir}: validation {r['status']}, {s['proved']}/{s['functions']} functions proved, "
      f"{s['roots_proved']}/{s['roots']} roots established, {s['roots_witnessed']}/{s['roots']} witnessed, "
      f"ir sha256 {'matches' if r['ir_sha256'] == digest else 'DIFFERS'}")
sys.exit(0 if ok else 1)
PY
