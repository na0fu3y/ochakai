/-
Reads one parsed query (Model.lean's `Query`, as JSON) on stdin and
prints a receipt. The verdict is `check`'s, the function
`check_sound` is about; the reasons beside a violation only explain it
and are not part of the proof.

Exit 0: ok. Exit 1: violation. Exit 3: the input is not a query.

`--eval` instead reads `{"query": ..., "db": {"<table>": [{...}, ...]}}`
and prints what the model says the query sums. The tests compare that
with what SQLite says, which is how the model is held to an engine.
-/
import Checker

open Lean RevenueSql

def violation (rule reason : String) : Json :=
  Json.mkObj [("rule", rule), ("reason", reason)]

partial def atoms : Cond → List Cond
  | .and p q | .or p q => atoms p ++ atoms q
  | .not p => atoms p
  | c => [c]

def statusHint (base : String) : Cond → Option String
  | .eq (.col c) (.str s) | .eq (.str s) (.col c) =>
    if c.col != "status" then none
    else if c.alias == base && s != "Complete" && s.toLower == "complete" then
      some s!"'{s}' は 'Complete' ではない。状態は大文字始まりで、小文字はエラーにならず 0 行を返す"
    else if c.alias != base && s == "Complete" then
      some s!"{c.alias}.status は明細の状態ではない。絞るのは {base}.status"
    else none
  | _ => none

def completeOnlyReasons (q : Query) : List Json :=
  let ok := match q.filter with
    | some c => guards q.alias c
    | none => false
  if ok then [] else
    let hints := match q.filter with
      | some c => (atoms c).filterMap (statusHint q.alias)
      | none => []
    let tail := if hints.isEmpty then "" else "(" ++ "。".intercalate hints.eraseDups ++ ")"
    [violation "complete-only"
      s!"WHERE が、すべての経路で {q.alias}.status = 'Complete' に絞っていない{tail}"]

def fanOutHint (j : Join) : String :=
  match j.table with
  | .inventory_items => "inventory_items は商品ごとに在庫の個体が何行もあり、明細に結ぶと増える(inventory_item_id は売れた個体を指さない)"
  | .events => "events はセッションの行で、明細と 1 対 1 のキーを持たない"
  | .order_items => "order_items をもう一度結ぶと、同じ注文の明細どうしが掛け合わさる"
  | _ => s!"ON が、先にあるテーブルの列から {j.alias} の主キーへの辺になっていない"

def joinReasons : Scope → List Join → List Json
  | _, [] => []
  | s, j :: js =>
    let here :=
      if s.find j.alias != none then
        [violation "count-once" s!"別名 {j.alias} が二度使われている"]
      else if joinOk s j then []
      else [violation "count-once" s!"{j.alias} への JOIN で、一つの明細が複数行になりうる: {fanOutHint j}"]
    here ++ joinReasons ((j.alias, j.table) :: s) js

def countOnceReasons (q : Query) : List Json :=
  (if q.sumDistinct then
    [violation "count-once" "SUM(DISTINCT sale_price) は同じ値段の明細をまとめて一つに数える"]
  else []) ++ joinReasons [(q.alias, q.table)] q.joins

def reasons (q : Query) : List Json :=
  let base := if q.table == .order_items then [] else
    [violation "complete-only" "FROM が order_items ではない"]
  let all := base ++ completeOnlyReasons q ++ countOnceReasons q
  if all.isEmpty then [violation "complete-only" "検査を通らなかった"] else all

def toValue : Json → Value
  | .str s => .str s
  | .num n => .int n.mantissa
  | _ => .null

def tableOf (s : String) : Except String Table := fromJson? (Json.str s)

def readDb (j : Json) : Except String Db := do
  let obj ← j.getObj?
  let mut tables : List (Table × List Row) := []
  for ⟨name, rows⟩ in obj.toArray do
    let t ← tableOf name
    let rows ← rows.getArr?
    let rows ← rows.toList.mapM fun r => do
      let cols ← r.getObj?
      pure (cols.toArray.toList.map fun ⟨k, v⟩ => (k, toValue v))
    tables := (t, rows) :: tables
  pure fun t => ((tables.find? (·.1 == t)).map (·.2)).getD []

/-- The model's SUM(sale_price) over the rows WHERE keeps. Parts the
checker does not read have no value here, so the tests use none. -/
def modelSum (db : Db) (q : Query) : Int :=
  let o : Oracle := ⟨fun _ _ => .null, fun _ _ => .u⟩
  let vals := (q.kept db o).filterMap fun e =>
    match e.get q.alias "sale_price" with
    | .int n => some n
    | _ => none
  (if q.sumDistinct then vals.eraseDups else vals).foldl (· + ·) 0

def eval (input : String) : Except String Int := do
  let j ← Json.parse input
  let q ← fromJson? (α := Query) (← j.getObjVal? "query")
  let db ← readDb (← j.getObjVal? "db")
  pure (modelSum db q)

def main (args : List String) : IO UInt32 := do
  let input ← (← IO.getStdin).readToEnd
  let out ← IO.getStdout
  if args == ["--eval"] then
    match eval input with
    | .ok n => out.putStrLn (toString n); return 0
    | .error e => IO.eprintln e; return 3
  match Json.parse input >>= fromJson? (α := Query) with
  | .error e =>
    out.putStrLn (Json.mkObj [("verdict", "unsupported"), ("reason", s!"クエリとして読めない: {e}")]).compress
    return 3
  | .ok q =>
    if check q then
      out.putStrLn (Json.mkObj [("verdict", "ok"), ("violations", Json.arr #[])]).compress
      return 0
    else
      out.putStrLn (Json.mkObj [("verdict", "violation"), ("violations", Json.arr (reasons q).toArray)]).compress
      return 1
