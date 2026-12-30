package facade4contactus

import (
	"context"
	"fmt"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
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

	if err = validateContactBeforeUpdate(params.Contact.Data); err != nil {
		return err
	}
	return updateLoadedContact(ctx, tx, request, params)
}

func validateContactBeforeUpdate(contact *dbo4contactus.ContactDbo) error {
	if err := contact.Validate(); err != nil {
		return fmt.Errorf("contact DBO is not valid after loading from DB: %w", err)
	}
	return nil
}

func updateLoadedContact(
	ctx context.Context,
	tx dal.ReadwriteTransaction,
	request dto4contactus.UpdateContactRequest,
	params *dal4contactus.ContactWorkerParams,
) (err error) {
	contact := params.Contact

	contactBrief := params.SpaceModuleEntry.Data.GetContactBriefByContactID(request.ContactID)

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
		if contactBrief != nil && (contactBrief.Names == nil || *contactBrief.Names != names) {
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

	if request.Roles != nil {
		// Read before updateContactRoles edits the document's roles in place.
		holdersBefore := dal4contactus.MembershipHolders(contact.Data.ContactBase, contactBrief)
		var contactFieldsUpdated []string
		if contactFieldsUpdated, err = updateContactRoles(params, *request.Roles); err != nil {
			return err
		}
		if len(contactFieldsUpdated) > 0 {
			updatedContactFields = append(updatedContactFields, contactFieldsUpdated...)
			// Copying the document's roles onto the brief can end a membership
			// the request never named: a brief that carries member while its
			// document does not loses it. When a contact that bound a member
			// ends without member, the change takes the membership-ending
			// authority (every bound user is the caller, or the caller manages
			// membership), since it triggers the member-removal hook.
			if len(holdersBefore) > 0 && !slices.Contains(contact.Data.Roles, const4contactus.SpaceMemberRoleMember) {
				if err = authorizeActingOnMembers(params.ContactusSpaceWorkerParams, contact.Data.ContactBase, contactBrief); err != nil {
					return err
				}
				// The holders' own user records, read before the first write,
				// tell a holder who still belongs through their own contact
				// from one who departs.
				if err = params.ReadUsersEvidence(ctx, tx, holdersBefore...); err != nil {
					return err
				}
			}
			if contactBrief != nil {
				if err = facade4invitus.CheckPreservedServerRoles(params.Space.ID, contactBrief.Roles, contact.Data.Roles); err != nil {
					return err
				}
				// The brief gets the document's whole role set, not only the
				// requested change: on a drifted contact that copy can add or
				// strip an authority-conferring role the request never named.
				// The brief's roles are what every role gate reads as
				// authority, so the effective change to the brief takes the
				// same gate as a requested one (REQ
				// authority-roles-need-a-grantor, setRoles check 7b).
				if err = authorizeBriefRoleChange(params, contactBrief.Roles, contact.Data.Roles); err != nil {
					return err
				}
				// Check 7c: whether the edit asked for it or the copy did it,
				// the Space keeps an owner (REQ last-owner-stays).
				if err = refuseLosingLastOwnerByRoles(params.ContactusSpaceWorkerParams, contact.ID, contact.Data.Roles); err != nil {
					return err
				}
				if err = mirrorContactRoles(ctx, tx, params, contactBrief.UserID, contact.Data.Roles); err != nil {
					return err
				}
				contactBrief.Roles = contact.Data.Roles
				updateContactBriefField("roles", contact.Data.Roles)
			}
		}
	}

	if len(params.ContactUpdates) > 0 {
		// A missing brief is re-created from the changed document, but only
		// for an active document: an archived or deleted contact has no brief
		// (REQ projections-consistent item 5, finding F11). The re-created
		// brief carries the document's roles, so it takes the same gates as
		// writing them: no server-assigned role, and an authority-conferring
		// role only by a grantor on a contact not bound to them.
		recreateBrief := contactBrief == nil && contact.Data.Status == dbmodels.StatusActive
		if recreateBrief {
			if err = facade4invitus.CheckClientAssignedSpaceRoles(params.Space.ID, contact.Data.Roles...); err != nil {
				return err
			}
			if err = authorizeBriefRecreation(params.ContactusSpaceWorkerParams, contact.Data.ContactBase); err != nil {
				return err
			}
			// Check 8b: the re-created brief may not bind a user another
			// contact's brief or active document binds (REQ
			// one-binding-per-user), the same rule as a restore's check 3b.
			if userID := contact.Data.UserID; userID != "" {
				bound, err := userBoundElsewhere(ctx, tx, params.Space.ID, params.SpaceModuleEntry.Data, contact.ID, userID)
				if err != nil {
					return err
				}
				if bound {
					return fmt.Errorf("%w: the contact's user is bound to another contact", facade.ErrBadRequest)
				}
			}
			if err = mirrorContactRoles(ctx, tx, params, contact.Data.UserID, contact.Data.Roles); err != nil {
				return err
			}
		}
		contact.Data.IncreaseVersion(params.Started, params.UserID())
		params.ContactUpdates = append(params.ContactUpdates, contact.Data.GetUpdates()...)
		if err = contact.Data.Validate(); err != nil {
			return fmt.Errorf("contact DBO is not valid after updating %d fields (%+v) and before storing changes DB: %w",
				len(updatedContactFields), updatedContactFields, err)
		}
		if err = dal4contactus.FlushContactUpdates(ctx, tx, params); err != nil {
			return err
		}
		if recreateBrief {
			params.SpaceModuleUpdates = append(params.SpaceModuleUpdates,
				params.SpaceModuleEntry.Data.SetContactBrief(contact.ID, &contact.Data.ContactBrief)...)
			params.SpaceModuleEntry.Record.MarkAsChanged()
		}
	}

	return nil
}
