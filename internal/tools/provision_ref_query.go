package tools

import (
	"strings"

	"github.com/ryzen3100/magyar-jogszabaly-mcp/v2/internal/statute"
)

// provisionRefQuery builds the parameterized exact-match condition, order and
// limit that find the one provision a typed reference names, for the three
// tools that look references up (get_provision, get_provision_eu_basis,
// validate_citation). ok is false when the input holds no usable reference.
func provisionRefQuery(documentID, input string) (query string, args []any, ok bool) {
	candidates := statute.SectionRefCandidates(input)
	if len(candidates) == 0 {
		return "", nil, false
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(candidates)), ",")
	args = append(args, documentID)
	for range 2 {
		for _, c := range candidates {
			args = append(args, c)
		}
	}
	where := "provision_ref IN (" + placeholders + ") OR section IN (" + placeholders + ")"
	// An article whose number no section shares is stored under the bare
	// number; its title tells it from a section.
	if number, ok := statute.ArticleNumber(candidates[0]); ok {
		where += " OR (section = ? AND title LIKE '%. cikk')"
		args = append(args, number)
	}
	query = "document_id = ? AND (" + where + ")"
	// The candidates drop the book of "6:22", for acts that store no books. In
	// the Civil Code they would find 2:2, whose reference is "s22". A section
	// with a book must therefore be named in full, or by its reference.
	if !isProvisionRef(input) {
		query += " AND (section NOT LIKE '%:%' OR section = ?)"
		args = append(args, candidates[0])
	}
	// "4–6. §" is stored as "s46", so "46" would find it. Only a typed range or
	// the reference itself does. The stored ranges have three kinds of dash.
	if !strings.ContainsAny(input, "-–—") {
		query += " AND (section NOT GLOB '*[-–—]*' OR provision_ref = ?)"
		args = append(args, strings.ToLower(strings.TrimSpace(input)))
	}
	return query + " ORDER BY section = ? DESC, id LIMIT 1", append(args, candidates[0]), true
}

// isProvisionRef reports whether the input is typed like a stored provision_ref
// ("s622"), which holds no colon.
func isProvisionRef(input string) bool {
	input = strings.ToLower(strings.TrimSpace(input))
	return len(input) > 1 && input[0] == 's' && input[1] >= '0' && input[1] <= '9' && !strings.Contains(input, ":")
}
