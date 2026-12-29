package agent

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/store"
)

// maxCatalog and maxSkillDescription bound what the list of Skills adds to
// every call: it is paid for on each question, a procedure or not.
const (
	maxCatalog          = 50
	maxSkillDescription = 200 // characters
)

// catalog names the Skills the agent may follow, so that it knows which
// procedures there are before it thinks to search for one. Only the ones a
// person confirmed: the rest are not to be followed, so naming them here
// would spend the context on a refusal. It lists as the person who asked,
// and a listing records no use of what it returns.
func (r *run) catalog(ctx context.Context) (string, error) {
	if r.svc.Store == nil {
		return "", nil // a unit test's service, which has a model and no base
	}
	page, err := r.svc.SearchOrList(ctx, "", "", "", store.Filter{
		Types: []domain.Type{domain.TypeSkills}, Trust: []domain.Trust{domain.TrustHuman}}, maxSkills)
	if err != nil {
		return "", err
	}
	var lines []string
	for _, h := range page.Hits {
		if h.Status != domain.StatusDeprecated {
			lines = append(lines, catalogLine(h.ID, h.Title, h.Description))
		}
	}
	if len(lines) == 0 {
		return "", nil
	}
	more := ""
	if n := len(lines) - maxCatalog; n > 0 {
		lines = lines[:maxCatalog]
		more = fmt.Sprintf("\n- ほかに %d 件ある。ここに合うものが無ければ search_concepts で探す。", n)
	}
	return systemCatalog + strings.Join(lines, "\n") + more, nil
}

// catalogLine is one Skill on one line, whatever its description holds.
func catalogLine(id, title, description string) string {
	line := "- " + id
	if title != "" {
		line += "「" + strings.Join(strings.Fields(title), " ") + "」"
	}
	description = strings.Join(strings.Fields(description), " ")
	if utf8.RuneCountInString(description) > maxSkillDescription {
		description = string([]rune(description)[:maxSkillDescription]) + "…"
	}
	if description != "" {
		line += ": " + description
	}
	return line
}
