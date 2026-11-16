package facade4contactus

import (
	"context"
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// UpdateContact sets contact fields
func UpdateContact(
	ctx facade.ContextWithUser,
	request dto4contactus.UpdateContactRequest,
) (
	contact dal4contactus.ContactEntry,
	contactusSpace dal4contactus.ContactusSpaceEntry,
	space dbo4spaceus.SpaceEntry,
	err error,
) {
	updateContactWorker := func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4contactus.ContactWorkerParams) (err error) {
		contact = params.Contact
		contactusSpace = params.SpaceModuleEntry
		space = params.Space
		return UpdateContactTx(ctx, tx, request, params)
	}
	err = dal4contactus.RunContactWorker(ctx, request.ContactRequest, updateContactWorker)
	return
}

// contactBriefFieldPath is the field path of a SINGLE field inside one
// contact's brief in the contactus space-module record.
//
// It exists so the contact ID stays exactly one path segment. The dotted-string
// form this replaced -- update.ByFieldName(fmt.Sprintf("contacts.%s.%s", id,
// field), ...) -- is not equivalent: update.ByFieldName SPLITS its argument on
// "." to build a nested path, so an ID containing a dot would silently address
// a deeper, wrong field. dal4contactus.NewContactKey panics on any ID that is
// not alphanumeric-or-underscore, so no dotted ID can reach a brief write
// today (TestContactIDCharsetExcludesDots pins that), which makes this defense
// in depth rather than a fix -- but stating the path explicitly means the
// correctness of these writes no longer depends on that charset invariant
// holding forever. TestContactBriefFieldPath_KeepsContactIDAsOneSegment pins
// the difference between the two forms.
func contactBriefFieldPath(contactID, field string) update.FieldPath {
	return update.FieldPath{"contacts", contactID, field}
}

// UpdateContactTx sets contact fields
func UpdateContactTx(
	ctx context.Context,
	tx dal.ReadwriteTransaction,
	request dto4contactus.UpdateContactRequest,
	params *dal4contactus.ContactWorkerParams,
) (err error) {
	if err = request.Validate(); err != nil {
		return
	}

	if request.Names != nil { // TODO: move this into `person` package.
		fullName := request.Names.FullName
		if fullName != "" {
			names := *request.Names
			names.FullName = ""
			if fullName == names.GetFullName() {
				request.Names.FullName = ""
			}
		}
	}
	return updateContactTxWorker(ctx, tx, request, params)
}

func updateContactTxWorker(
	ctx context.Context,
	tx dal.ReadwriteTransaction,
	request dto4contactus.UpdateContactRequest,
	params *dal4contactus.ContactWorkerParams,
) (err error) {

	if err = params.GetRecords(ctx, tx); err != nil {
		return err
	}

	contact := params.Contact

	if err = contact.Data.Validate(); err != nil {
		return fmt.Errorf("contact DBO is not valid after loading from DB: %w", err)
	}

	contactBrief := params.SpaceModuleEntry.Data.GetContactBriefByContactID(request.ContactID)
	// A missing brief is rebuilt from the document below, and only for an
	// active contact: an archived or deleted one has no brief by design, and
	// rebuilding one put a live, bound brief behind a contact that is not
	// active. Rebuilding restores the document's binding, so it is gated
	// (authorizeBriefRestore) before anything is written -- and only when the
	// request writes something, so a request that changes nothing is not
	// refused (Fable review round 5, item 13).
	rebuildBrief := contactBrief == nil && contact.Data.Status == dbmodels.StatusActive

	updateContactBriefField := func(field string, value any) {
		params.SpaceModuleEntry.Record.MarkAsChanged()
		params.SpaceModuleUpdates = append(params.SpaceModuleUpdates,
			update.ByFieldPath(contactBriefFieldPath(request.ContactID, field), value))
	}

	var updatedContactFields []string

	if request.Names != nil {
		names := *request.Names
		if contact.Data.Names == nil || *contact.Data.Names != names {
			updatedContactFields = append(updatedContactFields, "names")
			contact.Data.Names = request.Names
			params.ContactUpdates = append(params.ContactUpdates, update.ByFieldName("names", request.Names))
		}
		if contactBrief != nil && *contactBrief.Names != names {
			contactBrief.Names = &names
			updateContactBriefField("names", contact.Data.Names)
		}
	}
	if request.Address != nil && (contact.Data.Address == nil || *request.Address != *contact.Data.Address) {
		updatedContactFields = append(updatedContactFields, "address")
		contact.Data.Address = request.Address
		params.ContactUpdates = append(params.ContactUpdates, update.ByFieldName("address", request.Address))
	}

	if request.VatNumber != nil {
		if vat := *request.VatNumber; vat != contact.Data.VATNumber {
			updatedContactFields = append(updatedContactFields, "vatNumber")
			contact.Data.VATNumber = vat
			params.ContactUpdates = append(params.ContactUpdates, update.ByFieldName("vatNumber", vat))
		}
	}

	if request.Gender != "" {
		if request.Gender != contact.Data.Gender {
			updatedContactFields = append(updatedContactFields, "gender")
			contact.Data.Gender = request.Gender
			params.ContactUpdates = append(params.ContactUpdates, update.ByFieldName("gender", request.Gender))
		}
		if contactBrief != nil && contactBrief.Gender != request.Gender {
			contactBrief.Gender = request.Gender
			updateContactBriefField("gender", contact.Data.Gender)
		}
	}

	if request.AgeGroup != "" {
		if request.AgeGroup != contact.Data.AgeGroup {
			updatedContactFields = append(updatedContactFields, "ageGroup")
			contact.Data.AgeGroup = request.AgeGroup
			params.ContactUpdates = append(params.ContactUpdates, update.ByFieldName("ageGroup", contact.Data.AgeGroup))
		}
		if contactBrief != nil && contactBrief.AgeGroup != request.AgeGroup {
			contactBrief.AgeGroup = request.AgeGroup
			updateContactBriefField("ageGroup", contact.Data.AgeGroup)
		}
	}

	if request.DateOfBirth != nil {
		dob := *request.DateOfBirth
		if dob != contact.Data.DoB {
			updatedContactFields = append(updatedContactFields, "dob")
			contact.Data.DoB = dob
			params.ContactUpdates = append(params.ContactUpdates,
				update.ByFieldName("dob", dob))
		}
		if contactBrief != nil && contactBrief.DoB != dob {
			contactBrief.DoB = dob
			updateContactBriefField("dob", contact.Data.DoB)
		}
	}

	var rolesChange *contactRolesChange
	if request.Roles != nil {
		if rolesChange, err = updateContactRoles(ctx, tx, params, *request.Roles); err != nil {
			return err
		}
		if rolesChange != nil {
			if rolesChange.document.changed() {
				updatedContactFields = append(updatedContactFields, "roles")
			}
			// The brief takes the request's delta on its own roles
			// (updateContactRoles), never the document's roles wholesale.
			if rolesChange.brief != nil && rolesChange.brief.changed() {
				updateContactBriefField("roles", contactBrief.Roles)
			}
		}
	}

	// Every gate runs before the first write: the rebuild of a missing brief
	// is gated only when the request writes something.
	if rebuildBrief && (len(params.ContactUpdates) > 0 || rolesChange != nil) {
		if err = authorizeBriefRestore(params.ContactusSpaceWorkerParams, contact); err != nil {
			return err
		}
	}
	if rolesChange != nil {
		// Before FlushContactUpdates: its write must not precede the reads of
		// the ending routine.
		if err = writeContactRolesChange(ctx, tx, params, rolesChange); err != nil {
			return err
		}
	}

	if len(params.ContactUpdates) > 0 {
		contact.Data.IncreaseVersion(params.Started, params.UserID())
		params.ContactUpdates = append(params.ContactUpdates, contact.Data.GetUpdates()...)
		if err = contact.Data.Validate(); err != nil {
			return fmt.Errorf("contact DBO is not valid after updating %d fields (%+v) and before storing changes DB: %w",
				len(updatedContactFields), updatedContactFields, err)
		}
		if err = dal4contactus.FlushContactUpdates(ctx, tx, params); err != nil {
			return err
		}
		if rebuildBrief {
			// A new copy of the roles (restoredBrief): the request's own
			// grant, gated above, is all the authority it carries.
			var granted []string
			if request.Roles != nil {
				granted = request.Roles.Add
			}
			params.SpaceModuleUpdates = append(params.SpaceModuleUpdates,
				params.SpaceModuleEntry.Data.SetContactBrief(contact.ID, restoredBrief(contact, granted))...)
			params.SpaceModuleEntry.Record.MarkAsChanged()
		}
	}

	return nil
}
