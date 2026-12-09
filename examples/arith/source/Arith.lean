namespace Arith

/-- Saturating 32-bit addition. -/
def satAdd (a b : UInt32) : UInt32 :=
  if a + b < a then 0xFFFFFFFF else a + b

/-- Wrapping 16-bit multiplication. In C, `uint16_t * uint16_t` is computed
in `int` and can overflow it, so an emitter must widen first. -/
def mul16 (a b : UInt16) : UInt16 := a * b

/-- High half of the 32-bit product of two 16-bit values. -/
def mulHi16 (a b : UInt16) : UInt16 :=
  ((a.toUInt32 * b.toUInt32) >>> 16).toUInt16

/-- Rotate-like mix. Lean reduces the shift count modulo 8; C leaves
shifts by 8 or more of a promoted value undefined or surprising. -/
def mix8 (a n : UInt8) : UInt8 := (a <<< n) ^^^ (a >>> (8 - n))

/-- Quotient plus remainder. Lean defines `x / 0 = 0` and `x % 0 = x`;
in C both are undefined behaviour. -/
def divMod (a b : UInt64) : UInt64 := a / b + a % b

end Arith
