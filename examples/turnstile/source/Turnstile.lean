namespace Turnstile

/-- Where the turnstile is. -/
inductive State where
  | locked
  | unlocked
  | alarm

/-- What can happen to it. -/
inductive Event where
  | coin
  | push
  | kick
  | reset

/-- The single effect a transition asks the host to perform. -/
inductive Action where
  | none
  | unlock
  | lock
  | refund
  | siren

/-- The result of one step: the next state and its action. -/
structure Output where
  state : State
  action : Action

/-- One transition of the turnstile. -/
def step (s : State) (e : Event) : Output :=
  match s with
  | .locked =>
    match e with
    | .coin => ⟨.unlocked, .unlock⟩
    | .push => ⟨.locked, .none⟩
    | .kick => ⟨.alarm, .siren⟩
    | .reset => ⟨.locked, .none⟩
  | .unlocked =>
    match e with
    | .coin => ⟨.unlocked, .refund⟩
    | .push => ⟨.locked, .lock⟩
    | .kick => ⟨.unlocked, .none⟩
    | .reset => ⟨.unlocked, .none⟩
  | .alarm =>
    match e with
    | .reset => ⟨.locked, .none⟩
    | .coin => ⟨.alarm, .none⟩
    | .push => ⟨.alarm, .none⟩
    | .kick => ⟨.alarm, .none⟩

/-- The state a fresh turnstile starts in. -/
def initial : State := .locked

end Turnstile
