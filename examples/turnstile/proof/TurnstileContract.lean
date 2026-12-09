import Turnstile

namespace TurnstileContract
open Turnstile

-- Independent requirements, stated without the proofs.

/-- The gate is unlocked only by paying while locked. -/
def unlockOnlyByCoin : Prop := ∀ s e,
  (step s e).action = .unlock → s = .locked ∧ e = .coin

/-- Once the alarm sounds, only a reset leaves the alarm state. -/
def alarmSticky : Prop := ∀ e, e ≠ .reset → (step .alarm e).state = .alarm

/-- Every unlocked state was reached from a coin or was already unlocked. -/
def unlockedNeedsCoin : Prop := ∀ s e,
  (step s e).state = .unlocked → e = .coin ∨ s = .unlocked

/-- A fresh turnstile is locked. -/
def startsLocked : Prop := initial = .locked

end TurnstileContract
