package facade4contactus

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
)

type mockFailTx struct {
	dal.ReadwriteTransaction
	failUpdateRecord bool
	failParentUpdate bool
	failInsertRecord bool
	failQuery        bool
	queryRecords     []record.Record
}

func (m mockFailTx) Update(ctx context.Context, key *record.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	if m.failUpdateRecord {
		return errors.New("mock update error")
	}
	if m.failParentUpdate && key.Collection() == const4contactus.ContactsCollection {
		return errors.New("mock parent update error")
	}
	return m.ReadwriteTransaction.Update(ctx, key, updates, preconditions...)
}

func (m mockFailTx) Insert(ctx context.Context, record record.Record, options ...dal.InsertOption) error {
	if m.failInsertRecord {
		return errors.New("mock insert error")
	}
	return m.ReadwriteTransaction.Insert(ctx, record, options...)
}

func (m mockFailTx) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	if m.failQuery {
		return nil, errors.New("mock query error")
	}
	if qWithInto, ok := query.(interface{ IntoRecord() record.Record }); ok {
		_ = qWithInto.IntoRecord()
	}
	if len(m.queryRecords) == 0 {
		return dal.EmptyReader{}, nil
	}
	return dal.NewRecordsReader(m.queryRecords), nil
}

func helperSeedMember(t *testing.T, db dal.DB, userID, contactID string) {
	t.Helper()
	now := time.Now()
	c := dal4contactus.NewContactEntry(testSpaceID, contactID)
	c.Data.Type = briefs4contactus.ContactTypePerson
	c.Data.Status = dbmodels.StatusActive
	c.Data.Gender = dbmodels.GenderMale
	c.Data.AgeGroup = dbmodels.AgeGroupAdult
	c.Data.Names = &person.NameFields{FirstName: "Member"}
	c.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	c.Data.UserID = userID
	c.Data.Roles = []string{const4contactus.SpaceMemberRoleMember}
	c.Data.CreatedAt, c.Data.CreatedBy = now, userID
	require.NoError(t, c.Data.Validate())
	insertContactAndBrief(t, db, c, &c.Data.ContactBrief)
}

func TestCreateContact_SanitizationAndValidation(t *testing.T) {
	t.Run("sanitization", func(t *testing.T) {
		ctx, db := newTestDBWithSpace(t, testUserID)
		helperSeedMember(t, db, testUserID, "member1")

		personReq := &dto4contactus.CreatePersonRequest{
			ContactBase: briefs4contactus.ContactBase{
				Status: dbmodels.StatusActive,
				ContactBrief: briefs4contactus.ContactBrief{
					Type:     "", // Should be defaulted to Type
					Gender:   "", // Should be defaulted to GenderUnknown
					AgeGroup: "", // Should be defaulted to AgeGroupUnknown
					Names:    &person.NameFields{FirstName: "Child"},
				},
			},
		}
		personReq.Joined = true // Should be sanitized to false

		req := dto4contactus.CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:       dbmodels.StatusActive,
			Type:         briefs4contactus.ContactTypePerson,
			Person:       personReq,
		}

		c, err := CreateContact(userCtx(ctx, testUserID), false, req)
		require.NoError(t, err)
		assert.NotEmpty(t, c.ID)
		assert.False(t, req.Person.Joined)
		assert.Equal(t, string(briefs4contactus.ContactTypePerson), string(req.Person.Type))
		assert.Equal(t, dbmodels.GenderUnknown, req.Person.Gender)
		assert.Equal(t, dbmodels.AgeGroupUnknown, req.Person.AgeGroup)
	})

	t.Run("invalid_request", func(t *testing.T) {
		ctx, _ := newTestDBWithSpace(t, testUserID)
		_, err := CreateContact(userCtx(ctx, testUserID), false, dto4contactus.CreateContactRequest{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid CreateContactRequest")
	})
}

func TestCreateContactTx_ValidationAndMembership(t *testing.T) {
	t.Run("invalid_request", func(t *testing.T) {
		_, err := CreateContactTx(context.Background(), nil, false, dto4contactus.CreateContactRequest{}, nil)
		require.Error(t, err)
	})

	t.Run("get_records_error", func(t *testing.T) {
		db := sneatcoretesting.NewMemoryDB()
		ctx := context.Background()
		req := dto4contactus.CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:       dbmodels.StatusActive,
			Type:         briefs4contactus.ContactTypeCompany,
			Company:      &dto4contactus.CreateCompanyRequest{Title: "Company", CountryID: "US"},
		}
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := dal4spaceus.NewSpaceModuleWorkerParams(
				const4contactus.ExtensionID,
				dal4spaceus.NewSpaceWorkerParams(facade.NewUserContext(testUserID), testSpaceID),
				new(dbo4contactus.ContactusSpaceDbo),
			)
			_, err := CreateContactTx(ctx, tx, false, req, params)
			require.Error(t, err)
			return nil
		}))
	})

	t.Run("user_not_member_error", func(t *testing.T) {
		// Both testUserID and member2 are space users, but member2 has no contact brief in the space module
		ctx, db := newTestDBWithSpace(t, testUserID, "member2")
		helperSeedMember(t, db, testUserID, "member1")

		req := dto4contactus.CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:       dbmodels.StatusActive,
			Type:         briefs4contactus.ContactTypeCompany,
			Company:      &dto4contactus.CreateCompanyRequest{Title: "Company", CountryID: "US"},
		}
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := dal4spaceus.NewSpaceModuleWorkerParams(
				const4contactus.ExtensionID,
				dal4spaceus.NewSpaceWorkerParams(facade.NewUserContext("member2"), testSpaceID),
				new(dbo4contactus.ContactusSpaceDbo),
			)
			_, err := CreateContactTx(ctx, tx, false, req, params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "user is not a member of the space")
			return nil
		}))
	})
}

func TestCreateContactTx_Accounts(t *testing.T) {
	t.Run("query_error", func(t *testing.T) {
		ctx, db := newTestDBWithSpace(t, testUserID)
		helperSeedMember(t, db, testUserID, "member1")

		req := dto4contactus.CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:       dbmodels.StatusActive,
			Type:         briefs4contactus.ContactTypeCompany,
			Company:      &dto4contactus.CreateCompanyRequest{Title: "Company", CountryID: "US"},
		}
		req.Accounts = []string{"telegram:12345"}

		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := dal4spaceus.NewSpaceModuleWorkerParams(
				const4contactus.ExtensionID,
				dal4spaceus.NewSpaceWorkerParams(facade.NewUserContext(testUserID), testSpaceID),
				new(dbo4contactus.ContactusSpaceDbo),
			)
			mock := mockFailTx{ReadwriteTransaction: tx, failQuery: true}
			_, err := CreateContactTx(ctx, mock, true, req, params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "failed to load contacts records by account ID")
			return nil
		}))
	})

	t.Run("duplicate_account_error", func(t *testing.T) {
		ctx, db := newTestDBWithSpace(t, testUserID)
		helperSeedMember(t, db, testUserID, "member1")

		req := dto4contactus.CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:       dbmodels.StatusActive,
			Type:         briefs4contactus.ContactTypeCompany,
			Company:      &dto4contactus.CreateCompanyRequest{Title: "Company", CountryID: "US"},
		}
		req.Accounts = []string{"telegram:12345"}

		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := dal4spaceus.NewSpaceModuleWorkerParams(
				const4contactus.ExtensionID,
				dal4spaceus.NewSpaceWorkerParams(facade.NewUserContext(testUserID), testSpaceID),
				new(dbo4contactus.ContactusSpaceDbo),
			)
			existingRec := dal4contactus.NewContactEntry(testSpaceID, "c_existing").Record
			mock := mockFailTx{ReadwriteTransaction: tx, queryRecords: []record.Record{existingRec}}
			_, err := CreateContactTx(ctx, mock, true, req, params)
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrContactWithSameAccountKeyAlreadyExists)
			return nil
		}))
	})
}

func TestCreateContactTx_ParentAndRelatedErrors(t *testing.T) {
	t.Run("parent_get_error", func(t *testing.T) {
		ctx, db := newTestDBWithSpace(t, testUserID)
		helperSeedMember(t, db, testUserID, "member1")

		req := dto4contactus.CreateContactRequest{
			SpaceRequest:    dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:          dbmodels.StatusActive,
			Type:            briefs4contactus.ContactTypeCompany,
			Company:         &dto4contactus.CreateCompanyRequest{Title: "Company", CountryID: "US"},
			ParentContactID: "nonexistent",
		}

		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := dal4spaceus.NewSpaceModuleWorkerParams(
				const4contactus.ExtensionID,
				dal4spaceus.NewSpaceWorkerParams(facade.NewUserContext(testUserID), testSpaceID),
				new(dbo4contactus.ContactusSpaceDbo),
			)
			_, err := CreateContactTx(ctx, tx, true, req, params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "failed to get parent contact with ContactID=[nonexistent]")
			return nil
		}))
	})

	t.Run("related_update_member_agegroup_error", func(t *testing.T) {
		ctx, db := newTestDBWithSpace(t, testUserID)
		// Seed member with unknown AgeGroup
		now := time.Now()
		c := dal4contactus.NewContactEntry(testSpaceID, "member_unknown")
		c.Data.Type = briefs4contactus.ContactTypePerson
		c.Data.Status = dbmodels.StatusActive
		c.Data.Gender = dbmodels.GenderMale
		c.Data.AgeGroup = dbmodels.AgeGroupUnknown
		c.Data.Names = &person.NameFields{FirstName: "Member"}
		c.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
		c.Data.UserID = testUserID
		c.Data.Roles = []string{const4contactus.SpaceMemberRoleMember}
		c.Data.CreatedAt, c.Data.CreatedBy = now, testUserID
		require.NoError(t, c.Data.Validate())
		insertContactAndBrief(t, db, c, &c.Data.ContactBrief)

		req := dto4contactus.CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:       dbmodels.StatusActive,
			Type:         briefs4contactus.ContactTypeCompany,
			Company:      &dto4contactus.CreateCompanyRequest{Title: "Company", CountryID: "US"},
			WithRelated: dbo4linkage.WithRelated{
				Related: dbo4linkage.RelatedModules{
					string(const4contactus.ExtensionID): dbo4linkage.RelatedCollections{
						const4contactus.ContactsCollection: dbo4linkage.RelatedItems{
							"member_unknown": &dbo4linkage.RelatedItem{
								RolesOfItem: dbo4linkage.RelationshipRoles{
									dbmodels.RelationshipSpouse: &dbo4linkage.RelationshipRole{},
								},
							},
						},
					},
				},
			},
		}

		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := dal4spaceus.NewSpaceModuleWorkerParams(
				const4contactus.ExtensionID,
				dal4spaceus.NewSpaceWorkerParams(facade.NewUserContext(testUserID), testSpaceID),
				new(dbo4contactus.ContactusSpaceDbo),
			)
			mock := mockFailTx{ReadwriteTransaction: tx, failUpdateRecord: true}
			_, err := CreateContactTx(ctx, mock, true, req, params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "failed to update member record")
			return nil
		}))
	})

	t.Run("related_update_relationships_error", func(t *testing.T) {
		ctx, db := newTestDBWithSpace(t, testUserID)
		helperSeedMember(t, db, testUserID, "member1")

		req := dto4contactus.CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:       dbmodels.StatusActive,
			Type:         briefs4contactus.ContactTypeCompany,
			Company:      &dto4contactus.CreateCompanyRequest{Title: "Company", CountryID: "US"},
			WithRelated: dbo4linkage.WithRelated{
				Related: dbo4linkage.RelatedModules{
					string(const4contactus.ExtensionID): dbo4linkage.RelatedCollections{
						const4contactus.ContactsCollection: dbo4linkage.RelatedItems{
							"other": &dbo4linkage.RelatedItem{
								RolesToItem: dbo4linkage.RelationshipRoles{
									" colleague ": &dbo4linkage.RelationshipRole{},
								},
							},
						},
					},
				},
			},
		}

		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := dal4spaceus.NewSpaceModuleWorkerParams(
				const4contactus.ExtensionID,
				dal4spaceus.NewSpaceWorkerParams(facade.NewUserContext(testUserID), testSpaceID),
				new(dbo4contactus.ContactusSpaceDbo),
			)
			_, err := CreateContactTx(ctx, tx, true, req, params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "failed to update relationships in related items")
			return nil
		}))
	})

	t.Run("related_non_member_user_contact_not_found", func(t *testing.T) {
		ctx, db := newTestDBWithSpace(t, testUserID, "otheruser")
		req := dto4contactus.CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:       dbmodels.StatusActive,
			Type:         briefs4contactus.ContactTypeCompany,
			Company:      &dto4contactus.CreateCompanyRequest{Title: "Company", CountryID: "US"},
			WithRelated: dbo4linkage.WithRelated{
				Related: dbo4linkage.RelatedModules{
					string(const4contactus.ExtensionID): dbo4linkage.RelatedCollections{
						const4contactus.ContactsCollection: dbo4linkage.RelatedItems{
							"other": &dbo4linkage.RelatedItem{
								RolesOfItem: dbo4linkage.RelationshipRoles{
									"colleague": &dbo4linkage.RelationshipRole{},
								},
							},
						},
					},
				},
			},
		}

		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := dal4spaceus.NewSpaceModuleWorkerParams(
				const4contactus.ExtensionID,
				dal4spaceus.NewSpaceWorkerParams(facade.NewUserContext("otheruser"), testSpaceID),
				new(dbo4contactus.ContactusSpaceDbo),
			)
			_, err := CreateContactTx(ctx, tx, true, req, params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "contact with ContactID=[] is not found")
			return nil
		}))
	})

	t.Run("parent_update_error", func(t *testing.T) {
		ctx, db := newTestDBWithSpace(t, testUserID)
		helperSeedMember(t, db, testUserID, "member1")

		req := dto4contactus.CreateContactRequest{
			SpaceRequest:    dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:          dbmodels.StatusActive,
			Type:            briefs4contactus.ContactTypeCompany,
			Company:         &dto4contactus.CreateCompanyRequest{Title: "Company", CountryID: "US"},
			ParentContactID: "member1",
		}

		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := dal4spaceus.NewSpaceModuleWorkerParams(
				const4contactus.ExtensionID,
				dal4spaceus.NewSpaceWorkerParams(facade.NewUserContext(testUserID), testSpaceID),
				new(dbo4contactus.ContactusSpaceDbo),
			)
			mock := mockFailTx{
				ReadwriteTransaction: tx,
				failParentUpdate:     true,
			}
			_, err := CreateContactTx(ctx, mock, true, req, params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "failed to update parent contact")
			return nil
		}))
	})

	t.Run("generate_contact_id_error", func(t *testing.T) {
		ctx, db := newTestDBWithSpace(t, testUserID)
		helperSeedMember(t, db, testUserID, "member1")

		req := dto4contactus.CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:       dbmodels.StatusActive,
			Type:         briefs4contactus.ContactTypeCompany,
			Company:      &dto4contactus.CreateCompanyRequest{Title: "Company", CountryID: "US"},
		}

		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := dal4spaceus.NewSpaceModuleWorkerParams(
				const4contactus.ExtensionID,
				dal4spaceus.NewSpaceWorkerParams(facade.NewUserContext(testUserID), testSpaceID),
				new(dbo4contactus.ContactusSpaceDbo),
			)
			// Populate all 62^3 = 238,328 existing IDs in params.SpaceModuleEntry.Data.Contacts
			params.SpaceModuleEntry.Data.Contacts = make(map[string]*briefs4contactus.ContactBrief)
			chars := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
			dummyBrief := &briefs4contactus.ContactBrief{Type: briefs4contactus.ContactTypePerson}
			for i := 0; i < len(chars); i++ {
				for j := 0; j < len(chars); j++ {
					for k := 0; k < len(chars); k++ {
						id := string([]byte{chars[i], chars[j], chars[k]})
						params.SpaceModuleEntry.Data.Contacts[id] = dummyBrief
					}
				}
			}
			_, err := CreateContactTx(ctx, tx, true, req, params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "failed to generate contact ContactID")
			return nil
		}))
	})
}

func TestCreateContactTx_DifferentTypesAndFallbacks(t *testing.T) {
	t.Run("location_and_basic_and_family_country", func(t *testing.T) {
		ctx, db := newTestDBWithSpace(t, testUserID)
		helperSeedMember(t, db, testUserID, "member1")

		// 1. Create Location Contact
		reqLoc := dto4contactus.CreateContactRequest{
			SpaceRequest:    dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:          dbmodels.StatusActive,
			Type:            briefs4contactus.ContactTypeLocation,
			ParentContactID: "member1",
			Location: &dto4contactus.CreateLocationRequest{
				Title:   "Branch 1",
				Address: dbmodels.Address{City: "Dublin", CountryID: "IE"},
			},
		}
		locContact, err := CreateContact(userCtx(ctx, testUserID), false, reqLoc)
		require.NoError(t, err)
		assert.Equal(t, string(briefs4contactus.ContactTypeLocation), string(locContact.Data.Type))
		assert.Equal(t, "IE", locContact.Data.CountryID)

		// 2. Create Person Contact with explicit ContactID inheriting Family Space CountryID
		space := dbo4spaceus.NewSpaceEntry(testSpaceID)
		require.NoError(t, db.Get(ctx, space.Record))
		space.Data.CountryID = "IE"
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(ctx, space.Record)
		}))

		reqPerson := dto4contactus.CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:       dbmodels.StatusActive,
			Type:         briefs4contactus.ContactTypePerson,
			Person: &dto4contactus.CreatePersonRequest{
				ContactBase: briefs4contactus.ContactBase{
					Status: dbmodels.StatusActive,
					ContactBrief: briefs4contactus.ContactBrief{
						Type:     briefs4contactus.ContactTypePerson,
						Gender:   dbmodels.GenderFemale,
						AgeGroup: dbmodels.AgeGroupAdult,
						Names:    &person.NameFields{FirstName: "Anna"},
					},
				},
			},
			ContactID: "anna",
		}
		reqPerson.Accounts = []string{"telegram:999"}

		personContact, err := CreateContact(userCtx(ctx, testUserID), false, reqPerson)
		require.NoError(t, err)
		assert.Equal(t, "anna", personContact.ID)
		assert.Equal(t, "IE", personContact.Data.CountryID)
		assert.Equal(t, []string{"telegram:999"}, personContact.Data.Accounts)
	})

	t.Run("company_with_address", func(t *testing.T) {
		ctx, db := newTestDBWithSpace(t, testUserID)
		helperSeedMember(t, db, testUserID, "member1")

		reqComp := dto4contactus.CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:       dbmodels.StatusActive,
			Type:         briefs4contactus.ContactTypeCompany,
			Company: &dto4contactus.CreateCompanyRequest{
				Title:     "Acme Corp",
				CountryID: "US",
				Address:   &dbmodels.Address{City: "NYC", CountryID: "US"},
			},
		}
		compContact, err := CreateContact(userCtx(ctx, testUserID), false, reqComp)
		require.NoError(t, err)
		assert.Equal(t, string(briefs4contactus.ContactTypeCompany), string(compContact.Data.Type))
		assert.Equal(t, "US", compContact.Data.CountryID)
	})
}

func TestCreateContactTx_StorageErrors(t *testing.T) {
	t.Run("contact_invalid_before_insert", func(t *testing.T) {
		ctx, db := newTestDBWithSpace(t, testUserID)
		helperSeedMember(t, db, testUserID, "member1")

		// Animal created via Basic has no Gender, which fails ContactBase.Validate() with "bad value for field [gender]: missing required field"
		req := dto4contactus.CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:       dbmodels.StatusActive,
			Type:         briefs4contactus.ContactTypeAnimal,
			Basic:        &dto4contactus.CreateBasicContactRequest{Title: "Dog"},
		}

		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := dal4spaceus.NewSpaceModuleWorkerParams(
				const4contactus.ExtensionID,
				dal4spaceus.NewSpaceWorkerParams(facade.NewUserContext(testUserID), testSpaceID),
				new(dbo4contactus.ContactusSpaceDbo),
			)
			_, err := CreateContactTx(ctx, tx, true, req, params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "contact record is not valid")
			return nil
		}))
	})

	t.Run("space_module_insert_and_error", func(t *testing.T) {
		ctx, db := newTestDBWithSpace(t, testUserID)

		req := dto4contactus.CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:       dbmodels.StatusActive,
			Type:         briefs4contactus.ContactTypeCompany,
			Company:      &dto4contactus.CreateCompanyRequest{Title: "Company", CountryID: "US"},
		}

		// When SpaceModule does not exist, it inserts it
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := dal4spaceus.NewSpaceModuleWorkerParams(
				const4contactus.ExtensionID,
				dal4spaceus.NewSpaceWorkerParams(facade.NewUserContext(testUserID), testSpaceID),
				new(dbo4contactus.ContactusSpaceDbo),
			)
			// Mock insert failure
			mock := mockFailTx{ReadwriteTransaction: tx, failInsertRecord: true}
			_, err := CreateContactTx(ctx, mock, true, req, params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "faield to insert space contacts brief record")
			return nil
		}))
	})

	t.Run("space_module_update_error", func(t *testing.T) {
		ctx, db := newTestDBWithSpace(t, testUserID)
		helperSeedMember(t, db, testUserID, "member1")

		req := dto4contactus.CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:       dbmodels.StatusActive,
			Type:         briefs4contactus.ContactTypeCompany,
			Company:      &dto4contactus.CreateCompanyRequest{Title: "Company", CountryID: "US"},
		}

		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := dal4spaceus.NewSpaceModuleWorkerParams(
				const4contactus.ExtensionID,
				dal4spaceus.NewSpaceWorkerParams(facade.NewUserContext(testUserID), testSpaceID),
				new(dbo4contactus.ContactusSpaceDbo),
			)
			mock := mockFailTx{ReadwriteTransaction: tx, failUpdateRecord: true}
			_, err := CreateContactTx(ctx, mock, true, req, params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "failed to update space contact briefs")
			return nil
		}))
	})

	t.Run("contact_insert_error", func(t *testing.T) {
		ctx, db := newTestDBWithSpace(t, testUserID)
		helperSeedMember(t, db, testUserID, "member1")

		req := dto4contactus.CreateContactRequest{
			SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
			Status:       dbmodels.StatusActive,
			Type:         briefs4contactus.ContactTypeCompany,
			Company:      &dto4contactus.CreateCompanyRequest{Title: "Company", CountryID: "US"},
		}

		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			params := dal4spaceus.NewSpaceModuleWorkerParams(
				const4contactus.ExtensionID,
				dal4spaceus.NewSpaceWorkerParams(facade.NewUserContext(testUserID), testSpaceID),
				new(dbo4contactus.ContactusSpaceDbo),
			)
			mock := mockFailTx{ReadwriteTransaction: tx, failInsertRecord: true}
			_, err := CreateContactTx(ctx, mock, true, req, params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "failed to insert contact record")
			return nil
		}))
	})
}
