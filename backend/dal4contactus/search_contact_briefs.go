package dal4contactus

import (
	"context"
	"slices"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// SpaceContactQuery selects contact briefs of one Space by name.
type SpaceContactQuery struct {
	// Text is matched, case-insensitively and trimmed, as a substring of the
	// brief's title. Blank matches nothing.
	Text string
	// Limit caps the answer; zero or less answers nothing.
	Limit int
	// PersonsOnly keeps only person contacts (ContactTypePerson).
	PersonsOnly bool
}

// SpaceContactMatch is one matching contact brief.
type SpaceContactMatch struct {
	ContactID string
	Title     string
	Type      briefs4contactus.ContactType
	UserID    string
}

// SearchSpaceContactBriefs answers the Space's current members and contacts
// whose title contains q.Text (persons only when q.PersonsOnly), sorted by title (case-insensitive) then ID, at
// most q.Limit. It reads the Space's single Contactus brief list (one record,
// no collection scan) through tx; a nil tx uses the context's Sneat DB, as
// GetContactusSpace does. Excluded and former members are left out, as their
// member roles mark them. A Space without a Contactus record has no contacts.
func SearchSpaceContactBriefs(ctx context.Context, tx dal.ReadSession, spaceID coretypes.SpaceID, q SpaceContactQuery) ([]SpaceContactMatch, error) {
	needle := strings.ToLower(strings.TrimSpace(q.Text))
	if needle == "" || q.Limit <= 0 {
		return []SpaceContactMatch{}, nil
	}
	entry := NewContactusSpaceEntry(spaceID)
	if err := GetContactusSpace(ctx, tx, entry); err != nil {
		if record.IsNotFound(err) {
			return []SpaceContactMatch{}, nil
		}
		return nil, err
	}
	out := make([]SpaceContactMatch, 0, q.Limit)
	for id, brief := range entry.Data.Contacts {
		if brief == nil || !currentContact(brief.Roles) || (q.PersonsOnly && brief.Type != briefs4contactus.ContactTypePerson) {
			continue
		}
		title := brief.GetTitle()
		if strings.Contains(strings.ToLower(title), needle) {
			out = append(out, SpaceContactMatch{ContactID: id, Title: title, Type: brief.Type, UserID: brief.UserID})
		}
	}
	slices.SortFunc(out, func(a, b SpaceContactMatch) int {
		if c := strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)); c != 0 {
			return c
		}
		return strings.Compare(a.ContactID, b.ContactID)
	})
	return out[:min(len(out), q.Limit)], nil
}

// currentContact is false for an excluded or former member.
func currentContact(roles []string) bool {
	return !slices.Contains(roles, const4contactus.SpaceMemberRoleExcluded) && !slices.Contains(roles, const4contactus.SpaceMemberRoleExMember)
}
