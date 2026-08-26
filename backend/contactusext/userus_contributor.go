package contactusext

import (
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/userus/facade4userus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/strongo/strongoapp/with"
)

// userusContactusContributor implements facade4userus.ContactusCountryUpdater.
// It updates the user's contact country within a space, keeping userus decoupled
// from contactus DAL types. Logic moved here from facade4userus/set_user_country.go
// as part of the contactus cycle-break.
//
// The update is split into CollectUserContactCountryUpdates (reads only) and
// ApplyUserContactCountryUpdates (writes only) because facade4userus.SetUserCountry
// loops over every space inside one Firestore transaction, and Firestore requires
// ALL reads in a transaction to happen before ANY write - see
// facade4userus.ContactusCountryUpdater for the full rationale.
type userusContactusContributor struct{}

func (userusContactusContributor) CollectUserContactCountryUpdates(
	ctx facade.ContextWithUser,
	tx dal.ReadwriteTransaction,
	spaceID coretypes.SpaceID,
	userID string,
	countryID string,
) (pendingUpdates []facade4userus.ContactusCountryPendingUpdate, err error) {
	err = dal4contactus.RunContactusSpaceWorkerNoUpdate(ctx, tx, spaceID,
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams) (err error) {
			if err = params.GetRecords(ctx, tx, params.Space.Record); err != nil {
				return
			}

			if isUnknownCountryID(params.Space.Data.CountryID) {
				params.Space.Data.CountryID = countryID
				params.SpaceUpdates = append(params.SpaceUpdates, update.ByFieldName("countryID", countryID))
				params.Space.Record.MarkAsChanged()
			}
			contactID, userContactBrief := params.SpaceModuleEntry.Data.GetContactBriefByUserID(userID)
			if userContactBrief != nil && isUnknownCountryID(userContactBrief.CountryID) {
				userContactBrief.CountryID = countryID
				params.SpaceModuleUpdates = append(params.SpaceModuleUpdates,
					update.ByFieldPath([]string{"contacts", contactID, "countryID"}, countryID))
				params.SpaceModuleEntry.Record.MarkAsChanged()
				// Reading the individual contact record here is still safe: this whole
				// worker only ever reads (via params.GetRecords above and tx.Get here),
				// never writes - all writes for every space are deferred to
				// ApplyUserContactCountryUpdates, called once after every space has
				// been collected.
				userContact := dal4contactus.NewContactEntry(spaceID, contactID)
				if err = tx.Get(ctx, userContact.Record); err != nil {
					return
				}
				if isUnknownCountryID(userContact.Data.CountryID) {
					userContact.Data.CountryID = countryID
					pendingUpdates = append(pendingUpdates, facade4userus.ContactusCountryPendingUpdate{
						Key:     userContact.Key,
						Updates: []update.Update{update.ByFieldName("countryID", countryID)},
					})
				}
			}
			if params.Space.Record.HasChanged() && len(params.SpaceUpdates) > 0 {
				pendingUpdates = append(pendingUpdates, facade4userus.ContactusCountryPendingUpdate{
					Key:     params.Space.Key,
					Updates: params.SpaceUpdates,
				})
			}
			if params.SpaceModuleEntry.Record.HasChanged() && len(params.SpaceModuleUpdates) > 0 {
				pendingUpdates = append(pendingUpdates, facade4userus.ContactusCountryPendingUpdate{
					Key:     params.SpaceModuleEntry.Key,
					Updates: params.SpaceModuleUpdates,
				})
			}
			return nil
		})
	if err != nil {
		return nil, err
	}
	return pendingUpdates, nil
}

func (userusContactusContributor) ApplyUserContactCountryUpdates(
	ctx facade.ContextWithUser,
	tx dal.ReadwriteTransaction,
	updates []facade4userus.ContactusCountryPendingUpdate,
) error {
	for _, pendingUpdate := range updates {
		if err := tx.Update(ctx, pendingUpdate.Key, pendingUpdate.Updates); err != nil {
			return fmt.Errorf("failed to update record %s: %w", pendingUpdate.Key, err)
		}
	}
	return nil
}

// isUnknownCountryID mirrors facade4userus.IsUnknownCountryID as a small
// unexported helper so this file doesn't have to call across packages for it.
func isUnknownCountryID(countryID string) bool {
	return countryID == "" || countryID == with.UnknownCountryID
}
