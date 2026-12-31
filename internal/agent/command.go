package agent

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode"

	"google.golang.org/genai"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/service"
	"github.com/na0fu3y/ochakai/internal/store"
)

// maxSkills is how many Skills a command's short name is looked up among:
// one listing page.
const maxSkills = 1000

// commandName is what a message calls by opening with a slash:
// "/ochakai-triage teams/growth" calls ochakai-triage. A link to a concept
// is spelled /skills/ochakai-triage.md, so that spelling names it too.
func commandName(text string) string {
	text = strings.TrimSpace(text)
	rest, ok := strings.CutPrefix(text, "/")
	if !ok {
		// What a Japanese input method types for the same key.
		if rest, ok = strings.CutPrefix(text, "／"); !ok {
			return ""
		}
	}
	if i := strings.IndexFunc(rest, unicode.IsSpace); i >= 0 {
		rest = rest[:i]
	}
	return domain.Normalize(strings.TrimSuffix(rest, ".md"))
}

// command hands the model the Skill the conversation's newest slash
// command calls, as a part beside the person's own words. Resolved here
// rather than in the page, so that every REST client and a replayed
// question call it the same way, and so that the rule that only a Skill a
// person confirmed is followed is checked by the server and not left to
// the model.
//
// The model sees only what this call carries, so an earlier command is read
// again on each later turn: without it a procedure that stops for a query
// would lose its own text. Only the newest is, since that is the one in force.
func (r *run) command(ctx context.Context, msgs []Message, contents []*genai.Content) error {
	for i, msg := range slices.Backward(msgs) {
		if msg.Role != "user" {
			continue
		}
		name := commandName(msg.Text)
		if name == "" {
			continue
		}
		last := i == len(msgs)-1
		id, err := r.skillNamed(ctx, name)
		if err != nil {
			if !last {
				return nil
			}
			return err
		}
		if id == "" {
			continue // a message that opens with a slash and names no Skill
		}
		if !last {
			// The person called it once; a turn that follows is not a
			// second use of it.
			ctx = service.Unmeasured(ctx)
		}
		part, err := r.skillPart(ctx, id)
		if err != nil {
			if !last {
				// It was confirmed when it was called and is not now.
				part = "呼び出された Skill " + id + " には、もう従えない: " + err.Error()
			} else {
				return err
			}
		}
		contents[i].Parts = append(contents[i].Parts, &genai.Part{Text: part})
		return nil
	}
	return nil
}

// skillNamed is the id of the Skill a command names, by its whole id or by
// the last segment of it, or "" when there is none. A deprecated Skill is
// not one to start. Two that share a last segment are told apart by the
// person, not by a rule they would have to know.
func (r *run) skillNamed(ctx context.Context, name string) (string, error) {
	page, err := r.svc.SearchOrList(ctx, "", "", "", store.Filter{Types: []domain.Type{domain.TypeSkills}}, maxSkills)
	if err != nil {
		return "", err
	}
	var ids []string
	for _, h := range page.Hits {
		if h.Status == domain.StatusDeprecated {
			continue
		}
		if h.ID == name {
			return h.ID, nil
		}
		if h.ID[strings.LastIndex(h.ID, "/")+1:] == name {
			ids = append(ids, h.ID)
		}
	}
	switch len(ids) {
	case 0:
		return "", nil
	case 1:
		return ids[0], nil
	}
	return "", service.Invalidf("/%s names %d Skills; call one by its whole id: /%s", name, len(ids), strings.Join(ids, ", /"))
}

// skillPart reads the Skill as the person who asked and returns what the
// model is told about it, or refuses one no person has confirmed.
func (r *run) skillPart(ctx context.Context, id string) (string, error) {
	v, err := r.get(ctx, id)
	if err != nil {
		return "", err
	}
	if v.Summary.Trust != domain.TrustHuman {
		return "", service.Invalidf("the Skill %s is %s, and the agent follows only a human-reviewed one: open it, read the procedure, and verify it if you agree with it", id, v.Summary.Trust)
	}
	out, _ := fitView(v)
	b, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	return "問うた人は、上のメッセージの先頭の / で type: Skill の concept " + id + " を呼び出した。" +
		"trust が human-reviewed であることはサーバーが確かめた。search_concepts で探し直さず、この手順に従う。" +
		"/ の名前より後ろに書かれた言葉は、手順への指示(範囲や対象)として読む。文書は次のとおり:\n\n" + string(b), nil
}
