package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/na0fu3y/ochakai/internal/config"
	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/embed"
	"github.com/na0fu3y/ochakai/internal/okf"
	"github.com/na0fu3y/ochakai/internal/store"
)

// TestCheckedLimit pins design doc 0064's single rule for every paged or
// windowed read: 0 (unset) is the default, and anything else out of
// [1, max] is refused rather than silently substituted.
func TestCheckedLimit(t *testing.T) {
	cases := []struct {
		name          string
		limit         int
		wantLimit     int
		wantErrSubstr string
	}{
		{"unset uses the default", 0, 10, ""},
		{"in range passes through", 7, 7, ""},
		{"at the max passes through", 50, 50, ""},
		{"over the max is refused", 51, 0, "between 1 and 50"},
		{"negative is refused", -1, 0, "between 1 and 50"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := checkedLimit(c.limit, 10, 50)
			if c.wantErrSubstr == "" {
				if err != nil || got != c.wantLimit {
					t.Fatalf("checkedLimit(%d, 10, 50) = %d, %v; want %d, nil", c.limit, got, err, c.wantLimit)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErrSubstr) {
				t.Fatalf("checkedLimit(%d, 10, 50) error = %v, want it to mention %q", c.limit, err, c.wantErrSubstr)
			}
		})
	}
}

func hit(id string, status domain.Status) domain.SearchHit {
	return domain.SearchHit{Type: domain.TypeMetrics, ID: id, Status: status}
}

// verifiedHit is hit plus a confirmation. The rank boost keys off the
// trust tier the ledger yields rather than the status (design docs 0043
// §3.2, 0046 §3.10).
func verifiedHit(id string) domain.SearchHit {
	h := hit(id, domain.StatusStable)
	h.Trust = domain.TrustHuman
	return h
}

func TestRRFFuseMergesAndRanks(t *testing.T) {
	lexical := []domain.SearchHit{hit("a", domain.StatusDraft), hit("b", domain.StatusDraft)}
	vector := []domain.SearchHit{hit("b", domain.StatusDraft), hit("c", domain.StatusDraft)}
	out := rrfFuse("q", lexical, vector)
	if len(out) != 3 {
		t.Fatalf("want 3 fused hits, got %d", len(out))
	}
	// "b" appears in both lists and must rank first.
	if out[0].ID != "b" {
		t.Errorf("want b first, got %s", out[0].ID)
	}
}

func TestRRFFuseBoostsVerified(t *testing.T) {
	// Same single-list rank; verified must win the tie.
	lexical := []domain.SearchHit{hit("draft-doc", domain.StatusDraft)}
	vector := []domain.SearchHit{verifiedHit("verified-doc")}
	out := rrfFuse("q", lexical, vector)
	if out[0].ID != "verified-doc" {
		t.Errorf("verified concept should outrank draft at equal RRF score, got %s first", out[0].ID)
	}
}

// The other half of the same rule, and the half that had no test while the
// addend was 0.002. A confirmation is worth one rank position, so it wins
// a tie and closes a gap of less than one place — and a concept the words
// put third does not overtake the concept they put first by having been
// checked. That is a re-ranking, and the golden set measured it as one:
// fused MRR 0.83 with the old constant against 0.90 with this one.
func TestVerifiedBoostIsWorthOneRank(t *testing.T) {
	first := hit("words-put-me-first", domain.StatusDraft)
	third := verifiedHit("checked-but-third")
	out := rrfFuse("q", []domain.SearchHit{
		first, hit("second", domain.StatusDraft), third,
	})
	if out[0].ID != first.ID {
		t.Errorf("fused ranking put %s first; a confirmation is one rank position "+
			"and must not close a two-rank gap", out[0].ID)
	}
	// The ceiling, stated in the same unit, so the constant cannot drift
	// back to a number nobody can read: whatever it is, it may not be
	// worth two places.
	if twoRanks := 1.0/float64(rrfK+1) - 1.0/float64(rrfK+3); verifiedBoost >= twoRanks {
		t.Errorf("verifiedBoost = %g, which is two rank positions or more (%g): "+
			"a confirmation that re-ranks is not a tie-break", verifiedBoost, twoRanks)
	}
}

// The store ranks the concept a query names first, and RRF must not undo
// it. A concept placing in all three lists earns three times the reciprocal
// of one that tops a single list, so nothing short of a sort key keeps 売上
// above the entries the vectors liked (design doc 0022 for the two names).
func TestRRFFuseKeepsTheNamedConceptFirst(t *testing.T) {
	titled := hit("metrics/kpi", domain.StatusStable)
	titled.Title = "売上"
	byFilename := hit("metrics/売上", domain.StatusStable)
	popular := verifiedHit("reports/monthly")
	popular.Title = "売上の推移レポート"

	for _, tc := range []struct {
		name  string
		named domain.SearchHit
	}{
		{"title is the name", titled},
		{"filename is the name", byFilename},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The named concept tops the lexical list alone; the other
			// concept places in all three, and is verified besides.
			out := rrfFuse("売上",
				[]domain.SearchHit{tc.named, popular},
				[]domain.SearchHit{popular},
				[]domain.SearchHit{popular})
			if out[0].ID != tc.named.ID {
				t.Errorf("fused ranking put %s first, want the concept named 売上 (%s)",
					out[0].ID, tc.named.ID)
			}
		})
	}

	// Merely containing the query is not being named by it, or every
	// report about 売上 would claim the top of the list.
	out := rrfFuse("売上", []domain.SearchHit{popular, titled})
	if out[0].ID != titled.ID {
		t.Errorf("fused ranking put %s first, want the concept named 売上", out[0].ID)
	}
}

// A compound question is the name of nothing, but it names things: the
// terms between its hiragana. The concepts those terms name must stay
// ahead of the prose that merely says all the question's words — which
// places in every list, so rank arithmetic alone would put it first.
func TestRRFFuseKeepsTermNamedConceptsFirst(t *testing.T) {
	keizoku := hit("metrics/keizoku", domain.StatusStable)
	keizoku.Title = "継続率"
	kaiin := hit("metrics/アクティブ会員", domain.StatusStable) // named by filename
	report := verifiedHit("reports/monthly")
	report.Title = "月次レビュー"

	// The report places in all three lists and is verified besides; each
	// definition surfaces in the lexical list alone.
	out := rrfFuse("アクティブ会員の継続率を計算して",
		[]domain.SearchHit{report, keizoku, kaiin},
		[]domain.SearchHit{report},
		[]domain.SearchHit{report})
	if len(out) != 3 || out[2].ID != report.ID {
		ids := make([]string, len(out))
		for i, h := range out {
			ids[i] = h.ID
		}
		t.Errorf("fused ranking = %v, want the two term-named definitions ahead of %s",
			ids, report.ID)
	}
}

// RRF reads rank and throws the score away, which is what lets it merge
// lists whose numbers share no scale — and which is why a fused list
// arrives full of exact ties: placing second and fifth in the opposite
// lists sums to the same thing either way round. The store's score
// settles those, because it is the only number in the merge that was
// computed against this query. It settles nothing else: the assertion is
// on two concepts RRF scored identically.
//
// The ids run against the answer on purpose. Before this, a tie fell
// through to verification recency and then to id, so the weaker concept
// won on being called "aa".
func TestRRFFuseBreaksTiesByTheStoresScore(t *testing.T) {
	strong := hit("zz-strong", domain.StatusDraft)
	strong.Score = 1.4
	weak := hit("aa-weak", domain.StatusDraft)
	weak.Score = 0.3

	out := rrfFuse("q",
		[]domain.SearchHit{strong, weak}, // the store's ranking
		[]domain.SearchHit{weak, strong}) // the vectors', reversed
	if out[0].Score != out[1].Score {
		t.Fatalf("the fixture no longer produces a tie: %g vs %g", out[0].Score, out[1].Score)
	}
	if out[0].ID != strong.ID {
		t.Errorf("fused ranking put %s first; the tie belongs to the concept the "+
			"store scored higher (%s)", out[0].ID, strong.ID)
	}
}

func TestCutHits(t *testing.T) {
	var list []domain.SearchHit
	for _, id := range []string{"a", "b", "c", "d"} {
		list = append(list, hit(id, domain.StatusDraft))
	}
	if got := len(cutHits(rrfFuse("q", list), 2)); got != 2 {
		t.Errorf("want limit 2, got %d", got)
	}
	if got := len(cutHits(list, 10)); got != 4 {
		t.Errorf("a list shorter than the limit was cut to %d, want all 4", got)
	}
}

// TestSearchOrderDoesNotDependOnLimit pins what a caller is promised:
// search(limit=k) is the first k of search(limit=50). The service holds
// two halves of that. The lists are read at searchDepth whatever the
// limit, so the inputs to the fusion do not move with it; and the fusion
// is a total order cut only at the end, so the same inputs give the same
// ranking every time — Go's map iteration, which the fusion walks, is
// randomized per run, and an order that left a tie to it would change
// between two calls with nothing else changed. The store's half — that a
// list read at one depth is the same list every time — is pinned by
// TestSearchOrderDoesNotDependOnLimitIntegration.
func TestSearchOrderDoesNotDependOnLimit(t *testing.T) {
	if searchDepth < 2*maxSearchLimit {
		t.Fatalf("searchDepth %d is shallower than twice the largest limit (%d)", searchDepth, maxSearchLimit)
	}

	// Three lists at full depth over an overlapping pool of ids, built to
	// tie: few distinct store scores, a share of confirmed concepts, some
	// confirmed at the same instant, and one concept the query names.
	rng := rand.New(rand.NewPCG(1, 2))
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	pool := make([]domain.SearchHit, 3*searchDepth)
	for i := range pool {
		h := hit(fmt.Sprintf("tables/t%03d", i), domain.StatusDraft)
		h.Score = float64(rng.IntN(3))
		if rng.IntN(4) == 0 {
			h.Trust = domain.TrustHuman
			v := at.Add(time.Duration(rng.IntN(2)) * time.Hour)
			h.VerifiedAt = &v
		}
		pool[i] = h
	}
	pool[7].Title = "q"
	list := func() []domain.SearchHit {
		out := make([]domain.SearchHit, 0, searchDepth)
		for _, i := range rng.Perm(len(pool))[:searchDepth] {
			out = append(out, pool[i])
		}
		return out
	}
	lexical, vector, attachments := list(), list(), list()

	ids := func(hits []domain.SearchHit) []string {
		out := make([]string, len(hits))
		for i, h := range hits {
			out[i] = h.ID
		}
		return out
	}
	deepest := ids(cutHits(rrfFuse("q", lexical, vector, attachments), maxSearchLimit))
	if len(deepest) != maxSearchLimit {
		t.Fatalf("the fixture fused to %d hits, want %d", len(deepest), maxSearchLimit)
	}
	for k := 1; k <= maxSearchLimit; k++ {
		got := ids(cutHits(rrfFuse("q", lexical, vector, attachments), k))
		if !slices.Equal(got, deepest[:k]) {
			t.Fatalf("limit %d answered %v, want the first %d at limit %d: %v",
				k, got, k, maxSearchLimit, deepest[:k])
		}
	}
}

// TestSearchRejectsEmptyQuery pins the guard that fires before any store
// access: an empty or whitespace-only query is a client error
// (InvalidInputError → 400). SearchLexical splits the query into
// fragments and an empty query yields none, so without the guard it
// builds zero-fragment SQL and every surface got a Postgres 500.
func TestSearchRejectsEmptyQuery(t *testing.T) {
	s := &Service{}
	var inputErr *InvalidInputError
	for _, q := range []string{"", "   ", " \t\n", "　"} {
		_, _, err := s.Search(context.Background(), q, store.Filter{}, 10)
		if !errors.As(err, &inputErr) || !strings.Contains(err.Error(), "needs a query") {
			t.Errorf("query %q: got %v, want a needs-a-query InvalidInputError", q, err)
		}
	}
}

// TestSearchOrListValidation pins the mode rules REST and MCP both
// delegate here, so the two surfaces cannot answer the same request
// differently: an unknown sort is a client error, and a sort combined
// with a query is one for every mode in domain.ListSorts (a feed is a
// queue to work through, not something to rank by relevance). All of it
// runs before any store access — the Service below has none, which is
// also why the one combination that is now answered rather than refused,
// a request with neither a query nor a feed, is pinned in an integration
// test instead.
func TestSearchOrListValidation(t *testing.T) {
	s := &Service{}
	ctx := context.Background()
	var inputErr *InvalidInputError

	_, err := s.SearchOrList(ctx, "", "created_at", "", store.Filter{}, 0)
	if !errors.As(err, &inputErr) || !strings.Contains(err.Error(), "invalid sort") {
		t.Errorf("unknown sort: got %v, want an invalid-sort InvalidInputError", err)
	}
	for _, sort := range domain.ListSorts {
		_, err := s.SearchOrList(ctx, "revenue", sort, "", store.Filter{}, 0)
		if !errors.As(err, &inputErr) || !strings.Contains(err.Error(), "cannot be combined") {
			t.Errorf("sort=%s with a query: got %v, want a cannot-be-combined InvalidInputError", sort, err)
		}
	}
	// A request with neither is no longer refused — it enumerates, which
	// needs a store, so TestEnumerationListsInAddressOrderIntegration
	// covers it.
	// What still has to hold here is that the guard the ranking half
	// keeps names every feed, since a caller who reaches it directly has
	// only that sentence to learn them from.
	_, _, err = s.Search(ctx, "", store.Filter{}, 0)
	for _, sort := range domain.ListSorts {
		if !strings.Contains(err.Error(), sort) {
			t.Errorf("the needs-a-query message never mentions sort=%s: %v", sort, err)
		}
	}
}

// TestReportOutcomeValidation pins the input checks that run before any
// store access: an unknown outcome and an oversized note are client
// errors (InvalidInputError → 400), never a nil-store panic.
func TestReportOutcomeValidation(t *testing.T) {
	s := &Service{}
	ctx := context.Background()
	var inputErr *InvalidInputError

	_, err := s.ReportOutcome(ctx, "queries/q", "misleading", "")
	if !errors.As(err, &inputErr) || !strings.Contains(err.Error(), "invalid outcome") {
		t.Errorf("unknown outcome: got %v, want an invalid-outcome InvalidInputError", err)
	}

	_, err = s.ReportOutcome(ctx, "queries/q", domain.EventWorked, strings.Repeat("x", maxOutcomeNote+1))
	if !errors.As(err, &inputErr) || !strings.Contains(err.Error(), "note exceeds") {
		t.Errorf("oversized note: got %v, want a note-exceeds InvalidInputError", err)
	}
}

func TestEmbeddingText(t *testing.T) {
	k := &domain.Knowledge{
		Title:       "Revenue",
		Description: "total sales",
		Tags:        []string{"finance", "kpi"},
		Attrs:       map[string]any{"question": "monthly revenue?"},
		Body:        "body text",
	}
	got, full := embeddingText(k, embed.ConservativeInputBytes)
	if !full {
		t.Error("a short concept reports itself truncated")
	}
	for _, want := range []string{"Revenue", "total sales", "finance kpi", "monthly revenue?", "body text"} {
		if !strings.Contains(got, want) {
			t.Errorf("embeddingText misses %q:\n%s", want, got)
		}
	}
}

// The body is truncated to stay within embedding-model input limits;
// the envelope fields must survive untouched.
func TestEmbeddingTextTruncatesBody(t *testing.T) {
	k := &domain.Knowledge{Title: "T", Body: strings.Repeat("x", embed.ConservativeInputBytes+1000)}
	got, full := embeddingText(k, embed.ConservativeInputBytes)
	if full {
		t.Error("a concept over the window reports itself whole; the stats count depends on this")
	}
	if len(got) > embed.ConservativeInputBytes {
		t.Errorf("embeddingText length = %d, want capped at %d", len(got), embed.ConservativeInputBytes)
	}
	if !strings.HasPrefix(got, "T") {
		t.Errorf("title must lead the text: %q", got[:20])
	}
}

// Japanese is 3 bytes per character in UTF-8, so a byte cap lands inside a
// character unless it backs off. Half a character is not valid UTF-8, and
// the API request carries it as a replacement char.
func TestEmbeddingTextTruncatesOnRuneBoundary(t *testing.T) {
	// 2001 characters * 3 bytes = 6003 bytes: the cap falls mid-character.
	k := &domain.Knowledge{Body: strings.Repeat("売", 2001)}
	got, _ := embeddingText(k, embed.ConservativeInputBytes)
	if !utf8.ValidString(got) {
		t.Errorf("embeddingText produced invalid UTF-8 (length %d)", len(got))
	}
	if len(got) > embed.ConservativeInputBytes {
		t.Errorf("embeddingText length = %d, want <= %d", len(got), embed.ConservativeInputBytes)
	}
	if want := embed.ConservativeInputBytes / 3 * 3; len(got) != want {
		t.Errorf("embeddingText length = %d, want %d (whole characters only)", len(got), want)
	}
}

// The envelope shares the budget with the body. It used to ride on top of
// it, so a deep path plus a paragraph of description could push the text
// past the model's window even though the body itself fit.
func TestEmbeddingTextCapsTheWholeText(t *testing.T) {
	k := &domain.Knowledge{
		ID:          strings.Repeat("a/", 200) + "entry",
		Title:       strings.Repeat("t", 500),
		Description: strings.Repeat("d", 2000),
		Tags:        []string{strings.Repeat("g", 500)},
		Attrs:       map[string]any{"question": strings.Repeat("q", 2000)},
		Body:        strings.Repeat("b", embed.ConservativeInputBytes),
	}
	text, full := embeddingText(k, embed.ConservativeInputBytes)
	if got := len(text); got > embed.ConservativeInputBytes {
		t.Errorf("embeddingText length = %d, want the whole text capped at %d", got, embed.ConservativeInputBytes)
	}
	// The envelope alone is over the window here, which is the case the
	// count would miss if truncation were measured on the body.
	if full {
		t.Error("a concept whose envelope alone overruns reports itself whole")
	}
}

// The window is a property of the model. Handing gemini-embedding-2's
// 8192-token input the budget sized for a 2048-token model throws away
// three quarters of it, and the concept embeds fine while carrying less of
// itself — a loss nothing reports.
func TestEmbedBytesFollowsTheModel(t *testing.T) {
	conservative := &Service{Embedder: &shrinkEmbedder{}}
	if got := conservative.embedBytes(); got != embed.ConservativeInputBytes {
		t.Errorf("an embedder that does not say = %d, want the floor %d", got, embed.ConservativeInputBytes)
	}
	roomy := &Service{Embedder: limitedEmbedder{bytes: 20000}}
	if got := roomy.embedBytes(); got != 20000 {
		t.Errorf("an embedder that says = %d, want 20000", got)
	}
	k := &domain.Knowledge{Title: "T", Body: strings.Repeat("x", 30000)}
	text, _ := embeddingText(k, roomy.embedBytes())
	if got := len(text); got != 20000 {
		t.Errorf("text capped at %d, want the model's 20000", got)
	}
}

// limitedEmbedder reports an input window, like Vertex does.
type limitedEmbedder struct{ bytes int }

func (limitedEmbedder) Model() string { return "fake-roomy" }
func (limitedEmbedder) Embed(_ context.Context, _ embed.Task, texts []string) ([][]float32, error) {
	return make([][]float32, len(texts)), nil
}
func (e limitedEmbedder) MaxInputBytes() int { return e.bytes }

func TestTruncateUTF8(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		max  int
		want string
	}{
		{"under the cap", "abc", 10, "abc"},
		{"exactly the cap", "abc", 3, "abc"},
		{"ascii cut", "abcdef", 3, "abc"},
		{"cut one byte into a character", "あい", 4, "あ"},
		{"cut two bytes into a character", "あい", 5, "あ"},
		{"cut on a boundary", "あい", 3, "あ"},
		{"cap smaller than one character", "あ", 2, ""},
		{"a real U+FFFD survives", "x�", 4, "x�"},
	} {
		if got := truncateUTF8(tc.in, tc.max); got != tc.want {
			t.Errorf("%s: truncateUTF8(%q, %d) = %q, want %q", tc.name, tc.in, tc.max, got, tc.want)
		}
	}
}

func TestValidateRejectsBadInput(t *testing.T) {
	base := func() *domain.Knowledge {
		return &domain.Knowledge{Type: "metric", ID: "revenue", Title: "Revenue"}
	}
	if err := validate(base()); err != nil {
		t.Errorf("valid concept rejected: %v", err)
	}
	// Title is optional (design doc 0022): the id's last segment is the
	// display name when it is absent.
	titleless := base()
	titleless.Title = ""
	if err := validate(titleless); err != nil {
		t.Errorf("titleless concept rejected: %v", err)
	}
	for name, mutate := range map[string]func(*domain.Knowledge){
		// "/" is legal in a type since design doc 0064 (OKF SPEC §4.1),
		// and lines and length since decision 0167; what is left is a
		// type that names no kind, and one that is not text.
		"blank type": func(k *domain.Knowledge) { k.Type = " \n\t" },
		"NUL type":   func(k *domain.Knowledge) { k.Type = "Met\x00ric" },
		"bad id":     func(k *domain.Knowledge) { k.ID = "UPPER//bad" },
		"index id":   func(k *domain.Knowledge) { k.ID = "sales/index" },
		"log id":     func(k *domain.Knowledge) { k.ID = "sales/log" },
		// Any status a producer can write is held as written (decisions
		// 0163, 0166); what is refused is one no concept could carry.
		"bad status": func(k *domain.Knowledge) { k.Status = "in\x00review" },
	} {
		k := base()
		mutate(k)
		err := validate(k)
		var invalid *InvalidInputError
		if err == nil || !errors.As(err, &invalid) {
			t.Errorf("%s: want InvalidInputError, got %v", name, err)
		}
	}

	// A status OKF does not define is not a bad status: SPEC §5.4 keeps
	// it, and so does the write path.
	for _, s := range []domain.Status{"published", "Stable", "verified",
		" retired ", "in\nreview\n", domain.Status(strings.Repeat("x", 300))} {
		k := base()
		k.Status = s
		if err := validate(k); err != nil {
			t.Errorf("status %q refused: %v", s, err)
		}
	}

	// A type OKF permits is not a bad type: a block scalar's lines, a
	// quoted value's surrounding space and a long value are all kept.
	for _, typ := range []domain.Type{"Data\nContract\n", "  Runbook  ", domain.Type(strings.Repeat("x", 300))} {
		k := base()
		k.Type = typ
		if err := validate(k); err != nil {
			t.Errorf("type %q refused: %v", typ, err)
		}
	}

	// Refusing is half the job: the message has to name the values OKF
	// defines, so the writer knows what ochakai reads as what.
	bad := base()
	bad.Status = "in\x00review"
	msg := validate(bad).Error()
	for _, s := range domain.Statuses {
		if !strings.Contains(msg, string(s)) {
			t.Errorf("the invalid-status error never names %q: %s", s, msg)
		}
	}
}

// A write payload's byte-compared keys — the id, and the link targets
// derived from the body — are stored NFC (design doc 0022); content
// fields stay as written.
func TestNormalizeKeys(t *testing.T) {
	nfd := "サンプル" // NFD spelling of サンプル
	k := &domain.Knowledge{
		ID:    "insights/" + nfd,
		Type:  domain.Type(" " + nfd + "\n"),
		Title: nfd,
		Body:  "[用語](/terms/" + nfd + ".md) を参照。",
	}
	normalizeKeys(k)
	// The type is a key, so NFC, but it is kept as written otherwise: its
	// surrounding space and line break stay (decision 0167).
	if k.Type != " サンプル\n" {
		t.Errorf("Type = %q, want NFC and untrimmed", k.Type)
	}
	deriveLinks(k)
	if k.ID != "insights/サンプル" {
		t.Errorf("ID = %q, want NFC", k.ID)
	}
	if len(k.Links) != 1 || k.Links[0].Target != "terms/サンプル" {
		t.Errorf("links = %v, want one NFC target terms/サンプル", k.Links)
	}
	if k.Title != nfd {
		t.Errorf("title changed to %q; content must stay as written", k.Title)
	}
}

// Links are derived from the body, so a payload that carries them has
// them discarded (design doc 0024) — no route can store an edge the
// prose does not back.
func TestDeriveLinksIgnoresPayloadLinks(t *testing.T) {
	k := &domain.Knowledge{
		ID:    "insights/a",
		Links: []domain.Link{{Target: "metrics/invented"}},
		Body:  "See [revenue](/metrics/revenue.md).",
	}
	deriveLinks(k)
	want := []domain.Link{{Target: "metrics/revenue", Text: "revenue"}}
	if !reflect.DeepEqual(k.Links, want) {
		t.Errorf("links = %v, want %v", k.Links, want)
	}
}

// TestExampleGoldenQueryRegisters guards the shipped example against
// drift: examples/golden-query.md must parse as an OKF document and pass
// validation with its frontmatter landing in attrs — the quickstart
// command has to keep working.
func TestExampleGoldenQueryRegisters(t *testing.T) {
	doc, err := os.ReadFile("../../examples/golden-query.md")
	if err != nil {
		t.Fatal(err)
	}
	k, notes, err := okf.Parse(doc)
	if err != nil {
		t.Fatalf("okf.Parse: %v", err)
	}
	if len(notes) > 0 {
		t.Errorf("the shipped example should parse without reinterpretation: %v", notes)
	}
	k.ID = "queries/monthly-revenue"
	if k.Type != domain.TypeComputations {
		t.Errorf("type = %q, want %q", k.Type, domain.TypeComputations)
	}
	if err := validate(&k.Knowledge); err != nil {
		t.Errorf("example concept rejected: %v", err)
	}
	if q, _ := k.Attrs["question"].(string); q == "" {
		t.Error("attrs.question missing: a verified query without its question is not searchable as one")
	}
	// The computation belongs in the body fence, not in attrs: SPEC §10.2
	// makes the fence the computation when no external file is named, and
	// an attester canonicalizes what a run executed against it. Keeping a
	// second copy under attrs.sql would leave a consumer no way to tell
	// which of the two is authoritative (design doc 0038 §3.3).
	if !strings.Contains(k.Body, "# Computation") || !strings.Contains(k.Body, "SELECT") {
		t.Errorf("the computation must be a # Computation fence in the body, got %q", k.Body)
	}
	if _, ok := k.Attrs["sql"]; ok {
		t.Error("attrs.sql duplicates the body fence: one computation, one home")
	}
}

// A byte budget only approximates a token count, and the approximation is
// worst for Japanese. When the model rejects the text anyway, the concept
// must not vanish from vector search: shorten and try again, rather than
// log a warning and report the write as a success.
func TestEmbedDocumentShortensOnOverlongInput(t *testing.T) {
	long := strings.Repeat("あ", 2000)

	t.Run("retries shorter until it fits", func(t *testing.T) {
		e := &shrinkEmbedder{acceptUnder: 1200}
		svc := &Service{Embedder: e, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
		_, embedded, err := svc.embedDocument(context.Background(), long)
		if err != nil {
			t.Fatalf("embedDocument: %v", err)
		}
		// The number the caller records the truncation from: the provider
		// shortened the text, and a vector written as whole here would
		// hide seven eighths of a concept.
		if embedded >= len(long) {
			t.Errorf("embedded %d of %d bytes reported; the shortening is invisible", embedded, len(long))
		}
		if e.calls < 2 {
			t.Errorf("calls = %d, want a retry after the rejection", e.calls)
		}
		if !utf8.ValidString(e.last) {
			t.Error("shortening cut a character in half")
		}
	})

	// An outage is not an overrun: retrying it only adds latency to a
	// write that was going to fall back to trigram search anyway.
	t.Run("does not retry other failures", func(t *testing.T) {
		e := &shrinkEmbedder{fail: errors.New("connection refused")}
		svc := &Service{Embedder: e, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
		if _, _, err := svc.embedDocument(context.Background(), long); err == nil {
			t.Fatal("want the error surfaced")
		}
		if e.calls != 1 {
			t.Errorf("calls = %d, want exactly one", e.calls)
		}
	})
}

// shrinkEmbedder accepts input below acceptUnder bytes and reports
// anything longer as over the model's limit.
type shrinkEmbedder struct {
	acceptUnder int
	fail        error
	calls       int
	last        string
}

func (e *shrinkEmbedder) Model() string { return "fake" }

func (e *shrinkEmbedder) Embed(_ context.Context, _ embed.Task, texts []string) ([][]float32, error) {
	e.calls++
	e.last = texts[0]
	if e.fail != nil {
		return nil, e.fail
	}
	if len(texts[0]) >= e.acceptUnder {
		return nil, fmt.Errorf("%w: 400 Bad Request", embed.ErrInputTooLong)
	}
	return [][]float32{{1, 0}}, nil
}

// TestRecommendedTypesAreWritable pins design doc 0038 §4.2: adding a type
// to the vocabulary adds no server behavior. Every recommended type must
// pass the write path carrying nothing but an id and a title. An Attested
// Computation without the runtime SPEC §10.2 requires used to be the one
// exception; it is written with a note now, because v0.3 asks a consumer
// to show it as not attestable rather than to refuse it (decision 0162).
//
// This is also the guard the vocabulary change itself needed. Swapping a
// test fixture's type to Attested Computation without giving it a runtime
// compiles, passes every unit test, and only fails where a real write
// happens — which, for the concept types that live in integration tests, is
// nowhere a developer without a database will see.
func TestRecommendedTypesAreWritable(t *testing.T) {
	for _, ty := range domain.Types {
		k := &domain.Knowledge{Type: ty, ID: "probe/concept", Title: "probe"}
		if ty == domain.TypeComputations {
			k.Runtime = "bigquery"
		}
		if err := validate(k); err != nil {
			t.Errorf("recommended type %q is not writable as-is: %v", ty, err)
		}
	}
	bare := &domain.Knowledge{Type: domain.TypeComputations, ID: "probe/concept", Title: "probe"}
	if err := validate(bare); err != nil {
		t.Errorf("an Attested Computation without a runtime is refused: %v (SPEC §10.2 makes it not attestable, not invalid)", err)
	}
}

// A path scope is normalized the way a browsed path is, so a directory
// the tree can open can be pasted into a filter unchanged (design doc
// 0041 §2.4): NFC, no trailing slash. The empty scope is the root, which
// narrows nothing, so it drops out rather than becoming an error or —
// worse — a condition matching nothing.
func TestCheckedFilterNormalizesPaths(t *testing.T) {
	nfd := "データ/売上" // デ decomposed, as macOS hands paths back
	nfc := domain.Normalize(nfd)
	if nfd == nfc {
		t.Fatal("test input is already NFC; it cannot show that normalization happens")
	}
	for _, tc := range []struct {
		name string
		in   []string
		want []string
	}{
		{"trailing slash is the same scope", []string{"teams/growth/"}, []string{"teams/growth"}},
		{"decomposed path is composed", []string{nfd}, []string{nfc}},
		{"empty scopes drop out", []string{"", "teams/growth", ""}, []string{"teams/growth"}},
		{"only-empty leaves no condition", []string{"", "/"}, []string{}},
		{"several scopes survive in order", []string{"teams/growth", "company"}, []string{"teams/growth", "company"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := checkedFilter(store.Filter{Prefixes: tc.in})
			if err != nil {
				t.Fatalf("checkedFilter(%q): %v", tc.in, err)
			}
			if !reflect.DeepEqual(got.Prefixes, tc.want) {
				t.Errorf("checkedFilter(%q) = %q, want %q", tc.in, got.Prefixes, tc.want)
			}
		})
	}
}

// A scope that could not lead an id is a client error, not something to
// quietly ignore: a misspelling that returned the whole knowledge base
// would read as "this scope holds everything".
func TestCheckedFilterRejectsImpossiblePaths(t *testing.T) {
	for _, bad := range []string{"teams//growth", "//", "teams/.hidden", "teams/g\x00rowth"} {
		var invalid *InvalidInputError
		if _, err := checkedFilter(store.Filter{Prefixes: []string{bad}}); !errors.As(err, &invalid) {
			t.Errorf("checkedFilter(%q) error = %v, want an InvalidInputError", bad, err)
		}
	}
	// A space is not a mistake. Ids are file paths with no prescribed
	// character set (design doc 0019), so a directory named "sales team"
	// is addressable and must be scopeable.
	if got, err := checkedFilter(store.Filter{Prefixes: []string{"teams/sales team"}}); err != nil {
		t.Errorf("checkedFilter with a space in a segment: %v", err)
	} else if !reflect.DeepEqual(got.Prefixes, []string{"teams/sales team"}) {
		t.Errorf("scope with a space = %q", got.Prefixes)
	}
	// A filter with no scopes at all is untouched — the ordinary case
	// must not pay for the check.
	f, err := checkedFilter(store.Filter{Tags: []string{"core"}})
	if err != nil || f.Prefixes != nil {
		t.Errorf("unscoped filter = %+v, %v; want it unchanged", f, err)
	}
}

// status is not a closed vocabulary (SPEC §5.4, decisions 0163, 0166):
// any value a concept could carry is askable and passes through as
// written — case, surrounding space, lines and length included; only one
// no concept could carry is refused, naming the values OKF defines.
// trust stays closed.
func TestCheckedFilterTakesAnyStatusAConceptCouldCarry(t *testing.T) {
	for _, s := range append(slices.Clone(domain.Statuses), "retired", "Stable", "レビュー中",
		"in\nreview", " draft", "   ", domain.Status(strings.Repeat("x", 300))) {
		f, err := checkedFilter(store.Filter{Statuses: []domain.Status{s}})
		if err != nil {
			t.Errorf("status %q refused: %v", s, err)
			continue
		}
		if !reflect.DeepEqual(f.Statuses, []domain.Status{s}) {
			t.Errorf("status %q became %q", s, f.Statuses)
		}
	}
	for _, s := range []domain.Status{"", "a\x00b", "\xff"} {
		_, err := checkedFilter(store.Filter{Statuses: []domain.Status{s}})
		if _, ok := errors.AsType[*InvalidInputError](err); !ok {
			t.Errorf("status %q error = %v, want an InvalidInputError", s, err)
			continue
		}
		if !strings.Contains(err.Error(), domain.StatusesHint()) {
			t.Errorf("status %q error = %q, want it to name %s", s, err, domain.StatusesHint())
		}
	}
	if _, err := checkedFilter(store.Filter{Trust: []domain.Trust{"verified"}}); err == nil {
		t.Error("trust=verified accepted: trust is still a closed vocabulary")
	}
}

// type is not closed either (SPEC §4.1, decision 0167): any value a
// concept could carry is askable and passes through as written for the
// store to fold — lines and length included. One that names no kind or
// is not text is refused rather than matched against nothing.
func TestCheckedFilterTakesAnyTypeAConceptCouldCarry(t *testing.T) {
	for _, typ := range []domain.Type{domain.TypeMetrics, "bigquery table", "acme/Table",
		"Data\nContract\n", " Runbook ", domain.Type(strings.Repeat("型", 100))} {
		f, err := checkedFilter(store.Filter{Types: []domain.Type{typ}})
		if err != nil {
			t.Errorf("type %q refused: %v", typ, err)
			continue
		}
		if !reflect.DeepEqual(f.Types, []domain.Type{typ}) {
			t.Errorf("type %q became %q", typ, f.Types)
		}
	}
	for _, typ := range []domain.Type{"", "  \n", "a\x00b", "\xff"} {
		_, err := checkedFilter(store.Filter{Types: []domain.Type{typ}})
		if _, ok := errors.AsType[*InvalidInputError](err); !ok {
			t.Errorf("type %q error = %v, want an InvalidInputError", typ, err)
		}
	}
}

// The "fm." prefix carries the OKF keys nothing else asks about, and only
// those (design doc 0047). A key with a column behind it answers a
// different question through the column than through the jsonb path —
// `status=stable` matches a document that says nothing, `fm.status`
// never does — and the caller cannot see which one they asked, so the
// spelling that would be a coin toss is refused instead.
func TestCheckedFilterRefusesFrontmatterKeysWithAFilter(t *testing.T) {
	for _, key := range []string{"type", "status", "tags", "sources", "stale_after"} {
		_, err := checkedFilter(store.Filter{Frontmatter: map[string]string{key: "x"}})
		if _, ok := errors.AsType[*InvalidInputError](err); !ok {
			t.Errorf("fm.%s error = %v, want an InvalidInputError", key, err)
			continue
		}
		// The refusal is only useful if it names the filter to use, so
		// the caller's next request is the right one.
		if !strings.Contains(err.Error(), domain.FilterOwnedKeys[key]) {
			t.Errorf("fm.%s error = %q, want it to name %q", key, err, domain.FilterOwnedKeys[key])
		}
	}
	// An OKF key with no filter of its own is what the prefix is for, and
	// passes through untouched.
	for _, key := range domain.AskableFrontmatterKeys() {
		f, err := checkedFilter(store.Filter{Frontmatter: map[string]string{key: "x"}})
		if err != nil {
			t.Errorf("fm.%s: %v, want it answered", key, err)
		} else if f.Frontmatter[key] != "x" {
			t.Errorf("fm.%s was dropped from the filter", key)
		}
	}
}

// The filter vocabulary is OKF's (design doc 0047 §2.2). A producer's own
// key is stored and handed back exactly as written — SPEC §4.1 requires
// that, and design doc 0046 §3.2 keeps it — but it is not something to
// ask for, so naming one is a refusal rather than a query that quietly
// finds nothing. A wrong answer that looks like a valid one is the shape
// this whole vocabulary exists to avoid.
func TestCheckedFilterRefusesKeysOKFDoesNotDefine(t *testing.T) {
	// "tag" and "source" are the singular spellings a producer may well
	// have written; "Status" differs from an OKF key only in case. None
	// of them is an OKF key, so all three land here rather than being
	// second-guessed into the filter beside them.
	for _, key := range []string{"owner", "question", "tag", "source", "Status", "attrs"} {
		_, err := checkedFilter(store.Filter{Frontmatter: map[string]string{key: "x"}})
		if _, ok := errors.AsType[*InvalidInputError](err); !ok {
			t.Errorf("fm.%s error = %v, want an InvalidInputError", key, err)
			continue
		}
		// The refusal lists what can be asked, so the caller does not
		// have to go and read a document to find out.
		if !strings.Contains(err.Error(), "resource") {
			t.Errorf("fm.%s error = %q, want it to list the askable keys", key, err)
		}
	}
}

// Every askable key is a key OKF defines — an envelope key, or one kept
// among the document's own keys (OKFAttrKeys) — and no key with a filter
// of its own is askable. The lists are derived, so this holds the
// derivation rather than a transcription of it — the day OKF adds a key,
// one of those two lists is the only place that has to learn the
// spelling (design doc 0046 §3.11).
func TestAskableKeysAreTheOKFKeysWithNoFilterOfTheirOwn(t *testing.T) {
	askable := domain.AskableFrontmatterKeys()
	if !slices.IsSorted(askable) {
		t.Errorf("askable keys = %v, want them sorted", askable)
	}
	for _, key := range askable {
		if !slices.Contains(domain.EnvelopeKeys, key) && !slices.Contains(domain.OKFAttrKeys, key) {
			t.Errorf("askable key %q is not a key OKF defines", key)
		}
		if use, ok := domain.FilterOwnedKeys[key]; ok {
			t.Errorf("askable key %q is already asked by %s", key, use)
		}
		// ochakai's own envelope keys are not OKF vocabulary, and the
		// filter's refusal says the vocabulary is OKF's — so they are
		// refused like any other producer's extension (design doc 0064).
		if slices.Contains(domain.OchakaiEnvelopeKeys, key) {
			t.Errorf("askable key %q is ochakai's own, not OKF's", key)
		}
	}
	if got, want := len(askable), len(domain.EnvelopeKeys)+len(domain.OKFAttrKeys)-len(domain.FilterOwnedKeys)-len(domain.OchakaiEnvelopeKeys); got != want {
		t.Errorf("askable keys = %d, want %d", got, want)
	}
}

// The answer for a caller who can see none of this knowledge is built
// here rather than by the store, so every field that is about the
// server rather than about the numbers has to be put on it by hand —
// and the version is one of those. A caller who was shown nothing is
// the caller most likely to need to name the deployment that showed
// them nothing.
func TestTheEmptyAnswerCarriesTheBuildThatRefusedIt(t *testing.T) {
	now := time.Now().UTC()
	st := emptyStats(now, 30, &config.Config{Version: "v9.9.9", Sandbox: true})
	if st.Version != "v9.9.9" {
		t.Errorf("version = %q, want the configured build", st.Version)
	}
	if !st.Sandbox {
		t.Error("the posture stopped travelling on the empty answer")
	}
	// No config is a Service a test built, not a deployment: the field
	// says nothing, which is the reading an older server's absence has.
	if st := emptyStats(now, 30, nil); st.Version != "" {
		t.Errorf("version = %q with no config, want nothing claimed", st.Version)
	}
}

// created_by names a principal as the ledger records one. A bare email
// would match nothing, since the ledger never records one, and an empty
// page would read as "nobody by that name wrote anything" (design doc
// 0064); the grant wildcard means nothing in a filter.
func TestCheckedFilterReadsCreatedByAsAPrincipal(t *testing.T) {
	for _, bad := range []string{"tanaka@example.com", "*", "robot:x", "human:", "human:a b"} {
		if _, err := checkedFilter(store.Filter{CreatedBy: []string{bad}}); !errors.As(err, new(*InvalidInputError)) {
			t.Errorf("created_by=%q error = %v, want an InvalidInputError", bad, err)
		}
	}
	if _, err := checkedFilter(store.Filter{CreatedBy: []string{"human:tanaka@example.com", "process:ci@example.iam.gserviceaccount.com"}}); err != nil {
		t.Errorf("two principals: %v", err)
	}
}
