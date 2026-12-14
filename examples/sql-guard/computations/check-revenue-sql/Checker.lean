/-
The checker, and the proof that it is sound: when `check q` is true,
q keeps the two rules of Model.lean for every database.

The proof says nothing about whether those rules are the business's —
that is the person's ruling on policies/revenue-sql-rules.md — nor about
whether the parser read the SQL as BigQuery does.
-/
import Model

namespace RevenueSql

/-- The atom `<base>.status = 'Complete'`, either way round, or
`<base>.status IN ('Complete')`. -/
def isGuard (base : String) : Cond → Bool
  | .eq (.col c) (.str s) => c.alias == base && c.col == "status" && s == "Complete"
  | .eq (.str s) (.col c) => c.alias == base && c.col == "status" && s == "Complete"
  | .isIn (.col c) lits => c.alias == base && c.col == "status" && lits == ["Complete"]
  | _ => false

/-- WHERE keeps only rows the guard holds for: AND needs one side to
guard, OR needs both, and nothing under NOT counts. -/
def guards (base : String) : Cond → Bool
  | .and p q => guards base p || guards base q
  | .or p q => guards base p && guards base q
  | c => isGuard base c

def Scope := List (String × Table)

def Scope.find : Scope → String → Option Table
  | [], _ => none
  | (k, t) :: rest, a => if k = a then some t else Scope.find rest a

/-- `ON new.pk = old.fk`, where old is already in scope and the pair is
one of `edges`. -/
def sideOk (s : Scope) (j : Join) (new old : ColRef) : Bool :=
  new.alias == j.alias && old.alias != j.alias &&
  match s.find old.alias with
  | some t => edges.any fun ed =>
      ed.child == t && ed.fk == old.col && ed.parent == j.table && ed.pk == new.col
  | none => false

def joinOk (s : Scope) (j : Join) : Bool :=
  s.find j.alias == none &&
  (sideOk s j j.on.1 j.on.2 || sideOk s j j.on.2 j.on.1)

def joinsOk : Scope → List Join → Bool
  | _, [] => true
  | s, j :: js => joinOk s j && joinsOk ((j.alias, j.table) :: s) js

def check (q : Query) : Bool :=
  q.table == .order_items &&
  !q.sumDistinct &&
  joinsOk [(q.alias, q.table)] q.joins &&
  match q.filter with
  | some c => guards q.alias c
  | none => false

/-! ## complete-only -/

theorem Tri.and_t {a b : Tri} (h : a.and b = .t) : a = .t ∧ b = .t := by
  cases a <;> cases b <;> simp_all [Tri.and]

theorem Tri.or_t {a b : Tri} (h : a.or b = .t) : a = .t ∨ b = .t := by
  cases a <;> cases b <;> simp_all [Tri.or]

theorem eqV_t {a b : Value} (h : eqV a b = .t) : a = b := by
  cases a <;> cases b <;> simp_all [eqV] <;> split at h <;> simp_all

theorem isGuard_sound (base : String) (c : Cond) (o : Oracle) (e : Env)
    (hg : isGuard base c = true) (he : c.eval o e = .t) :
    e.get base "status" = .str "Complete" := by
  match c with
  | .eq (.col r) (.str s) =>
    simp only [isGuard, Bool.and_eq_true, beq_iff_eq] at hg
    obtain ⟨⟨ha, hc⟩, hs⟩ := hg
    subst ha hs
    simp only [Cond.eval, Operand.eval, hc] at he
    exact eqV_t he
  | .eq (.str s) (.col r) =>
    simp only [isGuard, Bool.and_eq_true, beq_iff_eq] at hg
    obtain ⟨⟨ha, hc⟩, hs⟩ := hg
    subst ha hs
    simp only [Cond.eval, Operand.eval, hc] at he
    exact (eqV_t he).symm
  | .isIn (.col r) lits =>
    simp only [isGuard, Bool.and_eq_true, beq_iff_eq] at hg
    obtain ⟨⟨ha, hc⟩, hl⟩ := hg
    subst ha hl
    simp only [Cond.eval, Operand.eval, hc] at he
    generalize e.get r.alias "status" = v at he ⊢
    cases v <;> simp_all [inV]
  | .eq (.col _) (.col _) | .eq (.col _) (.other _) | .eq (.str _) (.str _)
  | .eq (.str _) (.other _) | .eq (.other _) _ | .isIn (.str _) _ | .isIn (.other _) _
  | .and _ _ | .or _ _ | .not _ | .other _ => simp [isGuard] at hg

theorem guards_sound (base : String) (c : Cond) (o : Oracle) (e : Env)
    (hg : guards base c = true) (he : c.eval o e = .t) :
    e.get base "status" = .str "Complete" := by
  induction c with
  | and p q ihp ihq =>
    simp only [guards, Bool.or_eq_true] at hg
    obtain ⟨hp, hq⟩ := Tri.and_t he
    exact hg.elim (ihp · hp) (ihq · hq)
  | or p q ihp ihq =>
    simp only [guards, Bool.and_eq_true] at hg
    exact (Tri.or_t he).elim (ihp hg.1) (ihq hg.2)
  | eq a b => exact isGuard_sound base _ o e hg he
  | isIn a lits => exact isGuard_sound base _ o e hg he
  | not p _ => simp [guards, isGuard] at hg
  | other n => simp [guards, isGuard] at hg

theorem check_completeOnly (q : Query) (h : check q = true) : CompleteOnly q := by
  simp only [check, Bool.and_eq_true, beq_iff_eq, Bool.not_eq_true'] at h
  obtain ⟨⟨⟨ht, _⟩, _⟩, hw⟩ := h
  refine ⟨ht, fun db o e he => ?_⟩
  simp only [Query.kept, List.mem_filter] at he
  obtain ⟨_, hk⟩ := he
  cases hf : q.filter with
  | none => simp [hf] at hw
  | some c =>
    simp only [hf] at hw hk
    exact guards_sound q.alias c o e hw (by simpa using hk)

/-! ## count-once -/

/-- Every alias in scope names a row of its table. -/
def Inv (db : Db) (s : Scope) (e : Env) : Prop :=
  ∀ a t, s.find a = some t → ∃ r, e.find a = some r ∧ r ∈ db t

theorem valEq_comm (a b : Value) : valEq a b = valEq b a := by
  cases a <;> cases b <;> simp [valEq, eqV] <;> grind

theorem Env.get_cons_self (a : String) (p : Row) (e : Env) (c : String) :
    Env.get ((a, p) :: e) a c = p.get c := by
  simp [Env.get, Env.find]

theorem Env.get_cons_other {a b : String} (p : Row) (e : Env) (c : String) (h : b ≠ a) :
    Env.get ((a, p) :: e) b c = e.get b c := by
  simp [Env.get, Env.find, Ne.symm h]

theorem Env.find_of_some {e : Env} {a : String} {r : Row} (h : e.find a = some r) (c : String) :
    e.get a c = r.get c := by
  simp [Env.get, h]

/-- The heart of count-once: under the assumptions, a join along an edge
finds exactly one row, so it neither repeats nor drops the row it extends. -/
theorem step_one (db : Db) (hdb : Assumptions db) (s : Scope) (j : Join) (e : Env)
    (hj : joinOk s j = true) (hi : Inv db s e) :
    ∃ p ∈ db j.table, j.step db e = [(j.alias, p) :: e] := by
  simp only [joinOk, Bool.and_eq_true, Bool.or_eq_true] at hj
  obtain ⟨_, hside⟩ := hj
  -- Both orientations reduce to one: new = (j.alias, pk), old = (a, fk).
  have key : ∀ new old : ColRef, sideOk s j new old = true →
      (∀ p, valEq (Env.get ((j.alias, p) :: e) j.on.1.alias j.on.1.col)
                  (Env.get ((j.alias, p) :: e) j.on.2.alias j.on.2.col)
            = valEq (p.get new.col) (Env.get ((j.alias, p) :: e) old.alias old.col)) →
      ∃ p ∈ db j.table, j.step db e = [(j.alias, p) :: e] := by
    intro new old hs hpred
    simp only [sideOk, Bool.and_eq_true, beq_iff_eq, bne_iff_ne, ne_eq] at hs
    obtain ⟨⟨hnew, hold⟩, hm⟩ := hs
    cases hf : s.find old.alias with
    | none => simp [hf] at hm
    | some t =>
      simp only [hf, List.any_eq_true, Bool.and_eq_true, beq_iff_eq] at hm
      obtain ⟨ed, hed, ⟨⟨⟨hc, hfk⟩, hp⟩, hpk⟩⟩ := hm
      obtain ⟨r, hr, hrt⟩ := hi old.alias t hf
      subst hc
      obtain ⟨p, hfilter⟩ := hdb ed hed r hrt
      have hmatch : j.matches db e = [p] := by
        rw [← hfilter, Join.matches, hp]
        apply List.filter_congr
        intro x _
        rw [hpred x, Env.get_cons_other _ _ _ hold, Env.find_of_some hr, hpk, hfk]
      have hmem : p ∈ db j.table := by
        have : p ∈ [p] := List.mem_singleton_self p
        rw [← hmatch, Join.matches] at this
        exact (List.mem_filter.mp this).1
      refine ⟨p, hmem, ?_⟩
      unfold Join.step
      rw [hmatch]
      cases j.kind <;> rfl
  rcases hside with hs | hs
  · apply key _ _ hs
    intro p
    have hn : j.on.1.alias = j.alias := by
      simp only [sideOk, Bool.and_eq_true, beq_iff_eq] at hs; exact hs.1.1
    rw [hn, Env.get_cons_self]
  · apply key _ _ hs
    intro p
    have hn : j.on.2.alias = j.alias := by
      simp only [sideOk, Bool.and_eq_true, beq_iff_eq] at hs; exact hs.1.1
    rw [valEq_comm, hn, Env.get_cons_self]

theorem inv_cons (db : Db) (s : Scope) (j : Join) (e : Env) (p : Row)
    (hi : Inv db s e) (hp : p ∈ db j.table) :
    Inv db ((j.alias, j.table) :: s) ((j.alias, p) :: e) := by
  intro a t ht
  by_cases h : j.alias = a
  · subst h
    simp [Scope.find] at ht
    subst ht
    exact ⟨p, by simp [Env.find], hp⟩
  · simp [Scope.find, h] at ht
    simpa [Env.find, h] using hi a t ht

/-- An alias already in scope reads the same row after the join. -/
theorem find_cons_fresh (s : Scope) (j : Join) (e : Env) (p : Row) (b : String)
    (hfresh : s.find j.alias = none) (hb : (s.find b).isSome) :
    Env.find ((j.alias, p) :: e) b = e.find b := by
  have : j.alias ≠ b := by
    rintro rfl
    simp [hfresh] at hb
  simp [Env.find, this]

theorem joinAll_preserves (db : Db) (hdb : Assumptions db) :
    ∀ (js : List Join) (s : Scope) (envs : List Env) (b : String),
      joinsOk s js = true → (∀ e ∈ envs, Inv db s e) → (s.find b).isSome →
      (joinAll db js envs).map (fun e => e.find b) = envs.map (fun e => e.find b) := by
  intro js
  induction js with
  | nil => intro s envs b _ _ _; rfl
  | cons j js ih =>
    intro s envs b hok hinv hb
    simp only [joinsOk, Bool.and_eq_true] at hok
    obtain ⟨hj, hrest⟩ := hok
    have hfresh : s.find j.alias = none := by
      simp only [joinOk, Bool.and_eq_true, beq_iff_eq] at hj; exact hj.1
    -- Each env becomes exactly one env, with the same row under b.
    have step : ∀ envs : List Env, (∀ e ∈ envs, Inv db s e) →
        (envs.flatMap (j.step db)).map (fun e => e.find b) = envs.map (fun e => e.find b) ∧
        ∀ e' ∈ envs.flatMap (j.step db), Inv db ((j.alias, j.table) :: s) e' := by
      intro envs
      induction envs with
      | nil => simp
      | cons e rest ihr =>
        intro hall
        obtain ⟨p, hp, hstep⟩ := step_one db hdb s j e hj (hall e (by simp))
        obtain ⟨ihm, ihi⟩ := ihr (fun x hx => hall x (by simp [hx]))
        refine ⟨?_, ?_⟩
        · simp only [List.flatMap_cons, hstep, List.map_cons,
            List.singleton_append, ihm, find_cons_fresh s j e p b hfresh hb]
        · intro e' he'
          simp only [List.flatMap_cons, hstep, List.mem_append, List.mem_singleton] at he'
          rcases he' with rfl | he'
          · exact inv_cons db s j e p (hall e (by simp)) hp
          · exact ihi e' he'
    obtain ⟨hm, hi⟩ := step envs hinv
    have hb' : (Scope.find ((j.alias, j.table) :: s) b).isSome := by
      by_cases h : j.alias = b
      · simp [Scope.find, h]
      · simpa [Scope.find, h] using hb
    simp only [joinAll]
    rw [ih _ _ b hrest hi hb', hm]

theorem check_countOnce (q : Query) (h : check q = true) : CountOnce q := by
  simp only [check, Bool.and_eq_true, beq_iff_eq, Bool.not_eq_true'] at h
  obtain ⟨⟨⟨_, hd⟩, hj⟩, _⟩ := h
  refine ⟨hd, fun db hdb => ?_⟩
  have hinit : ∀ e ∈ (db q.table).map (fun r => [(q.alias, r)]),
      Inv db [(q.alias, q.table)] e := by
    intro e he a t ht
    simp only [List.mem_map] at he
    obtain ⟨r, hr, rfl⟩ := he
    by_cases h : q.alias = a
    · subst h; simp [Scope.find] at ht; subst ht; exact ⟨r, by simp [Env.find], hr⟩
    · simp [Scope.find, h] at ht
  rw [Query.joined, joinAll_preserves db hdb q.joins _ _ q.alias hj hinit (by simp [Scope.find])]
  simp [Env.find]

/-- What exit 0 means. -/
theorem check_sound (q : Query) (h : check q = true) : CompleteOnly q ∧ CountOnce q :=
  ⟨check_completeOnly q h, check_countOnce q h⟩

end RevenueSql
