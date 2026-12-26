package tools

import (
	"strings"

	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/statute"
)

// provisionRefQuery builds the parameterized exact-match WHERE fragment for a
// normalized provision-ref lookup: document_id plus provision_ref/section IN
// over the shared SectionRefCandidates. One construction point for all three
// ref-lookup tools (get_provision, get_provision_eu_basis, validate_citation).
func provisionRefQuery(documentID string, candidates []string) (string, []any) {
	placeholders := strings.TrimRight(strings.Repeat("?,", len(candidates)), ",")
	args := make([]any, 0, 2*len(candidates)+1)
	args = append(args, documentID)
	for _, c := range candidates {
		args = append(args, c)
	}
	for _, c := range candidates {
		args = append(args, c)
	}
	where := "provision_ref IN (" + placeholders + ") OR section IN (" + placeholders + ")"
	// An article whose number no section shares is stored under the bare
	// number; its title tells it from a section.
	if number, ok := statute.ArticleNumber(candidates[0]); ok {
		where += " OR (section = ? AND title LIKE '%. cikk')"
		args = append(args, number)
	}
	return "document_id = ? AND (" + where + ")", args
}
