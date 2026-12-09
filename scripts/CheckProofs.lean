-- 1. Each theorem proves exactly its independently written contract.
-- 2. No proof depends on anything beyond Lean's three standard axioms
--    (propext, Classical.choice, Quot.sound): no sorryAx, no native_decide
--    or bv_decide oracle axioms.
import ClampProofs
import TurnstileProofs
import ArithProofs
import ConnectionProofs
import ClampContract
import TurnstileContract
import ArithContract

example : ClampContract.bounded := ClampProofs.bounded
example : ClampContract.preserves := ClampProofs.preserves
example : ClampContract.idempotent := ClampProofs.idempotent
example : TurnstileContract.unlockOnlyByCoin := TurnstileProofs.unlockOnlyByCoin
example : TurnstileContract.alarmSticky := TurnstileProofs.alarmSticky
example : TurnstileContract.unlockedNeedsCoin := TurnstileProofs.unlockedNeedsCoin
example : TurnstileContract.startsLocked := TurnstileProofs.startsLocked
example : ArithContract.satAddGe := ArithProofs.satAddGe
example : ArithContract.satAddExact := ArithProofs.satAddExact
example : ArithContract.mulHi16Exact := ArithProofs.mulHi16Exact
example : ArithContract.mul16Wraps := ArithProofs.mul16Wraps
example : ArithContract.divModZero := ArithProofs.divModZero

open Lean Elab Command in
elab "#require_standard_axioms " ids:ident* : command => do
  let allowed := [``propext, ``Classical.choice, ``Quot.sound]
  for id in ids do
    let name ← liftCoreM <| realizeGlobalConstNoOverload id
    let axioms ← liftCoreM <| collectAxioms name
    for ax in axioms do
      unless allowed.contains ax do
        throwError "{name} depends on non-standard axiom {ax}"
    logInfo m!"{name}: {axioms.toList}"

#require_standard_axioms
  ClampProofs.bounded ClampProofs.preserves ClampProofs.idempotent
  TurnstileProofs.unlockOnlyByCoin TurnstileProofs.alarmSticky
  TurnstileProofs.unlockedNeedsCoin TurnstileProofs.startsLocked
  ArithProofs.satAddGe ArithProofs.satAddExact ArithProofs.mulHi16Exact
  ArithProofs.mul16Wraps ArithProofs.divModZero
  ConnectionProofs.no_double_open ConnectionProofs.close_always_reachable
  ConnectionProofs.close_in_two ConnectionProofs.restart_keeps_socket
  ConnectionProofs.handshake_deadline
