import Arith

namespace ArithProofs
open Arith

theorem satAddGe (a b : UInt32) : a ≤ satAdd a b := by
  unfold satAdd
  split
  · rw [UInt32.le_iff_toNat_le]
    have := a.toNat_lt
    simp
    omega
  · rename_i h
    rw [UInt32.lt_iff_toNat_lt] at h
    rw [UInt32.le_iff_toNat_le]
    omega

theorem satAddExact (a b : UInt32) (h : a.toNat + b.toNat < 2 ^ 32) :
    (satAdd a b).toNat = a.toNat + b.toNat := by
  have hlt : ¬ (a + b < a) := by
    rw [UInt32.lt_iff_toNat_lt, UInt32.toNat_add, Nat.mod_eq_of_lt h]
    omega
  simp only [satAdd, hlt, ite_false, UInt32.toNat_add, Nat.mod_eq_of_lt h]

theorem mulHi16Exact (a b : UInt16) :
    (mulHi16 a b).toNat = a.toNat * b.toNat / 2 ^ 16 := by
  have ha := a.toNat_lt
  have hb := b.toNat_lt
  have hp : a.toNat * b.toNat < 2 ^ 32 := by
    calc a.toNat * b.toNat < 2 ^ 16 * 2 ^ 16 := Nat.mul_lt_mul'' ha hb
      _ = 2 ^ 32 := by decide
  simp [mulHi16, UInt32.toNat_shiftRight, UInt32.toNat_mul, Nat.mod_eq_of_lt hp,
    Nat.shiftRight_eq_div_pow]
  omega

theorem mul16Wraps (a b : UInt16) : (mul16 a b).toNat = a.toNat * b.toNat % 2 ^ 16 := by
  simp [mul16, UInt16.toNat_mul]

theorem divModZero (a : UInt64) : divMod a 0 = a := by
  simp [divMod]

end ArithProofs
