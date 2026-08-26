package dal4contactus

import (
	"fmt"

	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"

	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	core "github.com/sneat-co/sneat-go-core"
)

// NewContactKey creates a new contact's key in format "spaceID:memberID"
func NewContactKey(spaceID coretypes.SpaceID, contactID string) *record.Key {
	if !core.IsAlphanumericOrUnderscore(contactID) {
		panic(fmt.Errorf("contactID should be alphanumeric, got: [%s]", contactID))
	}
	spaceModuleKey := dbo4spaceus.NewSpaceModuleKey(spaceID, const4contactus.ExtensionID)
	return record.NewKeyWithParentAndID(spaceModuleKey, dbo4contactus.SpaceContactsCollection, contactID)
}
