import Arith

namespace ArithContract
open Arith

/-- Saturating addition never wraps below its first argument. -/
def satAddGe : Prop := ∀ a b : UInt32, a ≤ satAdd a b

/-- Saturating addition is exact when the mathematical sum fits. -/
def satAddExact : Prop := ∀ a b : UInt32,
  a.toNat + b.toNat < 2 ^ 32 → (satAdd a b).toNat = a.toNat + b.toNat

/-- mulHi16 is the high half of the exact product. -/
def mulHi16Exact : Prop := ∀ a b : UInt16,
  (mulHi16 a b).toNat = a.toNat * b.toNat / 2 ^ 16

/-- mul16 wraps modulo 2^16. -/
def mul16Wraps : Prop := ∀ a b : UInt16,
  (mul16 a b).toNat = a.toNat * b.toNat % 2 ^ 16

/-- Dividing by zero returns the dividend, as Lean defines / and %. -/
def divModZero : Prop := ∀ a : UInt64, divMod a 0 = a

end ArithContract
