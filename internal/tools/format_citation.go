// format_citation — Format an Hungarian legal citation per standard
// conventions. Port of src/tools/format-citation.ts.

package tools

import (
	"context"
	"database/sql"
	"strings"
)

// formatCitationArgs mirrors FormatCitationInput.
type formatCitationArgs struct {
	Citation *string `json:"citation"`
	Format   *string `json:"format"`
}

// FormatCitationResult — singular object result.
type FormatCitationResult struct {
	Original  string `json:"original"`
	Formatted string `json:"formatted"`
	Format    string `json:"format"`
}

// FormatCitation is the exported handler for format_citation. It never
// returns empty results — an unparseable citation is echoed back verbatim as
// the act name — and never sets _metadata.note.
func FormatCitation(ctx context.Context, db *sql.DB, args map[string]any) (any, ResponseMetadata, error) {
	var parsed formatCitationArgs
	if err := decodeArgs(args, &parsed); err != nil {
		return nil, ResponseMetadata{}, err
	}
	if err := validateArgs(
		checkRequired("citation", parsed.Citation),
		checkMaxLength("citation", parsed.Citation, maxCitationLength),
		checkEnum("format", parsed.Format, formatEnumValues...),
	); err != nil {
		return nil, ResponseMetadata{}, err
	}

	format := "full"
	if parsed.Format != nil {
		format = *parsed.Format
	}
	trimmed := strings.TrimSpace(*parsed.Citation)

	reader := newCitationReader(db)
	parsedCitation, err := reader.read(ctx, trimmed)
	if err != nil {
		return nil, ResponseMetadata{}, err
	}

	act, section := trimmed, ""
	if parsedCitation != nil {
		act = parsedCitation.DocumentRef
		var docID, title string
		// A section after a name of the law ("Section 1 …") is looked up only to
		// tell it from a point or an article.
		if parsedCitation.Structured || parsedCitation.SectionRef != "" {
			docID, title, err = reader.findDocument(ctx, parsedCitation.DocumentRef)
			if err != nil {
				return nil, ResponseMetadata{}, err
			}
		}
		if parsedCitation.Structured {
			// Structured references (Hungarian formal, database ID) additionally
			// get their full title resolved from the database.
			switch {
			case docID == "":
				act = strings.TrimSpace(parsedCitation.DocumentRef + " " + parsedCitation.LawName)
			case !lawNameFits(parsedCitation.LawName, title):
				act, parsedCitation.SectionRef = trimmed, "" // a section of some other law
			default:
				act = title
			}
		}
		// Writes a point or an article typed as a bare number the way it is cited.
		if docID != "" && !parsedCitation.SectionMark && parsedCitation.SectionRef != "" {
			if _, err := reader.findProvision(ctx, docID, parsedCitation); err != nil {
				return nil, ResponseMetadata{}, err
			}
		}
		section = parsedCitation.SectionRef
	}

	var formatted string
	switch {
	case section == "":
		formatted = act
	case format == "pinpoint":
		formatted = sectionLabel(section)
	default:
		formatted = act + " " + sectionLabel(section)
	}

	return FormatCitationResult{
		Original:  *parsed.Citation,
		Formatted: formatted,
		Format:    format,
	}, GenerateResponseMetadata(ctx, db), nil
}
