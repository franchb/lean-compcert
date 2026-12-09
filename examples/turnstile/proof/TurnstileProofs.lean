import Turnstile

namespace TurnstileProofs
open Turnstile

theorem unlockOnlyByCoin (s : State) (e : Event) :
    (step s e).action = .unlock → s = .locked ∧ e = .coin := by
  cases s <;> cases e <;> simp [step]

theorem alarmSticky (e : Event) : e ≠ .reset → (step .alarm e).state = .alarm := by
  cases e <;> simp [step]

theorem unlockedNeedsCoin (s : State) (e : Event) :
    (step s e).state = .unlocked → e = .coin ∨ s = .unlocked := by
  cases s <;> cases e <;> simp [step]

theorem startsLocked : initial = .locked := rfl

end TurnstileProofs
