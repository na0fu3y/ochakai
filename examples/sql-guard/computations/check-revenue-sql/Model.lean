/-
The SQL subset the checker reads, what such a query does to a database,
and the two rules of policies/revenue-sql-rules.md as propositions over
every database.

Nothing here runs SQL. `Query.joined` and `Query.kept` are a model of
what BigQuery does with FROM, JOIN and WHERE; that the model agrees with
BigQuery is tested, not proved (check_revenue_sql_test.py).
-/
import Lean.Data.Json

namespace RevenueSql

open Lean (ToJson FromJson)

inductive Table where
  | order_items | orders | products | users
  | distribution_centers | inventory_items | events
  deriving DecidableEq, Repr, ToJson, FromJson

inductive Value where
  | null
  | str (s : String)
  | int (n : Int)
  deriving DecidableEq, Repr

/-- A row is its columns by name; a column it lacks reads as NULL. -/
abbrev Row := List (String × Value)

def Row.get : Row → String → Value
  | [], _ => .null
  | (k, v) :: rest, c => if k = c then v else Row.get rest c

/-- The rows in scope for one output row, by alias, newest first. An
alias a LEFT JOIN found nothing for is absent, so its columns are NULL. -/
abbrev Env := List (String × Row)

def Env.find : Env → String → Option Row
  | [], _ => none
  | (k, r) :: rest, a => if k = a then some r else Env.find rest a

def Env.get (e : Env) (a c : String) : Value :=
  match e.find a with
  | some r => r.get c
  | none => .null

structure ColRef where
  alias : String
  col : String
  deriving DecidableEq, Repr, ToJson, FromJson

/-- An operand the checker does not read is `other`: its value is
whatever the oracle says, for every oracle. -/
inductive Operand where
  | col (c : ColRef)
  | str (s : String)
  | other (id : Nat)
  deriving Repr, ToJson, FromJson

/-- A WHERE clause. A condition the checker does not read is `other`. -/
inductive Cond where
  | eq (a b : Operand)
  | isIn (a : Operand) (lits : List String)
  | and (p q : Cond)
  | or (p q : Cond)
  | not (p : Cond)
  | other (id : Nat)
  deriving Repr, ToJson, FromJson

inductive JoinKind where
  | inner | left
  deriving DecidableEq, Repr, ToJson, FromJson

structure Join where
  kind : JoinKind
  table : Table
  alias : String
  on : ColRef × ColRef
  deriving Repr, ToJson, FromJson

/-- `SELECT ... SUM([DISTINCT] <alias>.sale_price) ... FROM <table> <alias>
<joins> [WHERE <filter>]`. Everything else in the SELECT list, GROUP BY,
HAVING and ORDER BY neither adds a row nor removes one before the sum,
so it is not modelled. -/
structure Query where
  table : Table
  alias : String
  joins : List Join
  filter : Option Cond
  sumDistinct : Bool
  deriving Repr, ToJson, FromJson

/-! ## Three-valued logic, as SQL has it -/

inductive Tri where
  | t | f | u
  deriving DecidableEq, Repr

def Tri.and : Tri → Tri → Tri
  | .f, _ => .f
  | _, .f => .f
  | .t, .t => .t
  | _, _ => .u

def Tri.or : Tri → Tri → Tri
  | .t, _ => .t
  | _, .t => .t
  | .f, .f => .f
  | _, _ => .u

def Tri.not : Tri → Tri
  | .t => .f
  | .f => .t
  | .u => .u

def eqV : Value → Value → Tri
  | .null, _ => .u
  | _, .null => .u
  | a, b => if a = b then .t else .f

def inV : Value → List String → Tri
  | .null, _ => .u
  | .str s, lits => if s ∈ lits then .t else .f
  | .int _, _ => .f

/-- What the parts the checker does not read evaluate to. The rules are
stated for every oracle, so the checker may not rely on them. -/
structure Oracle where
  val : Nat → Env → Value
  atom : Nat → Env → Tri

def Operand.eval (o : Oracle) (e : Env) : Operand → Value
  | .col c => e.get c.alias c.col
  | .str s => .str s
  | .other n => o.val n e

def Cond.eval (o : Oracle) (e : Env) : Cond → Tri
  | .eq a b => eqV (a.eval o e) (b.eval o e)
  | .isIn a lits => inV (a.eval o e) lits
  | .and p q => (p.eval o e).and (q.eval o e)
  | .or p q => (p.eval o e).or (q.eval o e)
  | .not p => (p.eval o e).not
  | .other n => o.atom n e

/-! ## Executing FROM, JOIN and WHERE -/

abbrev Db := Table → List Row

/-- An equality that holds: NULL equals nothing. -/
def valEq (a b : Value) : Bool := eqV a b == .t

def Join.matches (db : Db) (j : Join) (e : Env) : List Row :=
  (db j.table).filter fun p =>
    let e' : Env := (j.alias, p) :: e
    valEq (e'.get j.on.1.alias j.on.1.col) (e'.get j.on.2.alias j.on.2.col)

def Join.step (db : Db) (j : Join) (e : Env) : List Env :=
  match j.kind, j.matches db e with
  | .left, [] => [e]
  | _, ms => ms.map fun p => (j.alias, p) :: e

def joinAll (db : Db) : List Join → List Env → List Env
  | [], envs => envs
  | j :: js, envs => joinAll db js (envs.flatMap (j.step db))

/-- The rows after FROM and the joins, before WHERE. -/
def Query.joined (db : Db) (q : Query) : List Env :=
  joinAll db q.joins ((db q.table).map fun r => [(q.alias, r)])

/-- The rows WHERE keeps: those it is true for, not false or unknown. -/
def Query.kept (db : Db) (o : Oracle) (q : Query) : List Env :=
  (q.joined db).filter fun e =>
    match q.filter with
    | none => true
    | some c => c.eval o e == .t

/-! ## The rules -/

/-- complete-only: the query sums order_items, and every row it keeps,
in every database and for every reading of the parts the checker does
not read, is an item whose status is 'Complete'. -/
def CompleteOnly (q : Query) : Prop :=
  q.table = .order_items ∧
  ∀ db o, ∀ e ∈ q.kept db o, e.get q.alias "status" = .str "Complete"

/-- A child column that points at its parent's primary key. -/
structure Edge where
  child : Table
  fk : String
  parent : Table
  pk : String

def edges : List Edge := [
  ⟨.order_items, "order_id", .orders, "order_id"⟩,
  ⟨.order_items, "product_id", .products, "id"⟩,
  ⟨.order_items, "user_id", .users, "id"⟩,
  ⟨.orders, "user_id", .users, "id"⟩,
  ⟨.products, "distribution_center_id", .distribution_centers, "id"⟩
]

/-- What the policy assumes of the data: every child row's column is
filled and points at exactly one parent row. -/
def Assumptions (db : Db) : Prop :=
  ∀ ed ∈ edges, ∀ r ∈ db ed.child, ∃ p,
    (db ed.parent).filter (fun p => valEq (p.get ed.pk) (r.get ed.fk)) = [p]

/-- count-once: no DISTINCT in the sum, and in every database the policy's
assumptions hold for, the joins leave each order_items row exactly once
and in order: none repeated, none dropped. -/
def CountOnce (q : Query) : Prop :=
  q.sumDistinct = false ∧
  ∀ db, Assumptions db →
    (q.joined db).map (fun e => e.find q.alias) = (db q.table).map some

end RevenueSql
