package dbo4contactus

import (
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
)

type ContactusSpaceDbo struct {
	// PrivateMembershipGate is set only by the native private admission owner.
	// It fences legacy personal-index membership writers without changing other
	// products' ordinary gated membership behavior.
	PrivateMembershipGate      string         `json:"privateMembershipGate,omitempty" firestore:"privateMembershipGate,omitempty"`
	TotalContactsCountByStatus map[string]int `json:"totalContactsCountByStatus,omitempty" firestore:"totalContactsCountByStatus,omitempty"`
	briefs4contactus.WithSingleSpaceContactsWithoutContactIDs[*briefs4contactus.ContactBrief]
}

func (v *ContactusSpaceDbo) Validate() error {
	return v.WithSingleSpaceContactsWithoutContactIDs.Validate()
}
