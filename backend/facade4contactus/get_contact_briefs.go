package facade4contactus

import (
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
)

// GetContactBriefs returns the brief index of contacts in a space (id → brief).
func GetContactBriefs(ctx facade.ContextWithUser, request dto4spaceus.SpaceRequest) (contacts map[string]*briefs4contactus.ContactBrief, err error) {
	if err = request.Validate(); err != nil {
		return
	}
	err = dal4contactus.RunContactusSpaceWorker(ctx, request,
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams) (err error) {
			if err = params.GetRecords(ctx, tx); err != nil {
				return
			}
			contacts = params.SpaceModuleEntry.Data.Contacts
			return nil
		},
	)
	if err != nil {
		err = fmt.Errorf("GetContactBriefs(): %w", err)
	}
	return
}
