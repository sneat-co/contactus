package dal4contactus

import (
	dalrecord "github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"

	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
)

type ContactusSpaceEntry = dalrecord.DataWithID[coretypes.ExtID, *dbo4contactus.ContactusSpaceDbo]

func NewContactusSpaceKey(spaceID coretypes.SpaceID) *dalrecord.Key {
	return dbo4spaceus.NewSpaceModuleKey(spaceID, const4contactus.ExtensionID)
}

func NewContactusSpaceEntry(spaceID coretypes.SpaceID) ContactusSpaceEntry {
	return NewContactusSpaceEntryWithData(spaceID, new(dbo4contactus.ContactusSpaceDbo))
}

func NewContactusSpaceEntryWithData(spaceID coretypes.SpaceID, data *dbo4contactus.ContactusSpaceDbo) ContactusSpaceEntry {
	return dbo4spaceus.NewSpaceModuleEntry(spaceID, const4contactus.ExtensionID, data)
}
