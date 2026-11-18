package dal4contactus

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

// Exposes only ReadSession, deliberately not ReadTransaction or a writer.
type memberRoomSession struct {
	dal.ReadSession
	t                          *testing.T
	multiErr, getErr, queryErr error
	rows                       []record.Record
	replaceRows                bool
	gets, multis, queries      int
	absent                     int
	afterMulti                 func([]record.Record)
}

func (s *memberRoomSession) GetMulti(ctx context.Context, records []record.Record) error {
	s.multis++
	if s.multiErr != nil {
		return s.multiErr
	}
	if err := s.ReadSession.GetMulti(ctx, records); err != nil {
		return err
	}
	if s.afterMulti != nil {
		s.afterMulti(records)
	}
	if s.absent > 0 && s.absent <= 3 {
		records[s.absent-1].SetError(record.ErrRecordNotFound)
	}
	return nil
}
func (s *memberRoomSession) Get(ctx context.Context, r record.Record) error {
	s.gets++
	if s.getErr != nil {
		return s.getErr
	}
	if err := s.ReadSession.Get(ctx, r); err != nil {
		return err
	}
	if s.absent == 4 {
		r.SetError(record.ErrRecordNotFound)
	}
	return nil
}
func (s *memberRoomSession) ExecuteQueryToRecordsReader(ctx context.Context, q dal.Query) (dal.RecordsReader, error) {
	s.queries++
	require.Equal(s.t, 2, q.Limit())
	if s.queryErr != nil {
		return nil, s.queryErr
	}
	if s.replaceRows {
		if len(s.rows) == 0 {
			return dal.EmptyReader{}, nil
		}
		return dal.NewRecordsReader(s.rows), nil
	}
	return s.ReadSession.ExecuteQueryToRecordsReader(ctx, q)
}
func memberRoomRead(t *testing.T, db dal.DB, configure func(*memberRoomSession)) (got MemberRoomAuthority, err error) {
	t.Helper()
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		session := &memberRoomSession{ReadSession: tx, t: t}
		if configure != nil {
			configure(session)
		}
		_, isTx := any(session).(dal.ReadTransaction)
		require.False(t, isTx)
		got, err = ReadMemberRoomAuthority(ctx, session, authoritySpaceID, authorityUserID)
		require.Equal(t, 1, session.multis)
		return nil
	}))
	return
}
func TestMemberRoomAuthorityRoleFacts(t *testing.T) {
	for _, role := range []string{const4contactus.SpaceMemberRoleContributor, const4contactus.SpaceMemberRoleOwner, const4contactus.SpaceMemberRoleAdmin} {
		for _, scenario := range []string{"all", "user_lag", "user_stale", "contact_module_conflict"} {
			t.Run(role+"/"+scenario, func(t *testing.T) {
				db := sneatcoretesting.NewMemoryDB()
				seed := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
				if scenario != "user_stale" {
					seed.contact.Data.Roles = append(seed.contact.Data.Roles, role)
					seed.module.Data.Contacts[authorityContactID].Roles = append(seed.module.Data.Contacts[authorityContactID].Roles, role)
				}
				if scenario != "user_lag" {
					seed.user.Data.Spaces[string(authoritySpaceID)].Roles = append(seed.user.Data.Spaces[string(authoritySpaceID)].Roles, role)
				}
				if scenario == "contact_module_conflict" {
					seed.module.Data.Contacts[authorityContactID].Roles = []string{"member"}
				}
				seed.insert(t, db)
				got, err := memberRoomRead(t, db, nil)
				if scenario == "contact_module_conflict" {
					require.ErrorIs(t, err, ErrMemberRoomAuthorityDenied)
					require.Zero(t, got)
					return
				}
				require.NoError(t, err)
				require.True(t, got.Member)
				require.Equal(t, authorityContactID, got.ContactID)
				require.Equal(t, scenario == "all" && role == "contributor", got.Contributor)
				require.Equal(t, scenario == "all" && role == "owner", got.Owner)
				require.Equal(t, scenario == "all" && role == "admin", got.Admin)
			})
		}
	}
	t.Run("order_unrelated_and_legacy_metadata", func(t *testing.T) {
		db := sneatcoretesting.NewMemoryDB()
		s := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
		s.contact.Data.Roles = []string{"admin", "member", "owner", "contributor", "other"}
		s.module.Data.Contacts[authorityContactID].Roles = []string{"contributor", "owner", "member", "admin"}
		s.user.Data.Spaces[string(authoritySpaceID)].Roles = []string{"member", "owner", "admin", "contributor", "user-only"}
		s.module.Data.UserIDs = nil
		s.insert(t, db)
		got, err := memberRoomRead(t, db, nil)
		require.NoError(t, err)
		require.Equal(t, MemberRoomAuthority{ContactID: authorityContactID, Member: true, Contributor: true, Owner: true, Admin: true}, got)
		got.ContactID = "changed"
		got.Owner = false
		again, err := memberRoomRead(t, db, nil)
		require.NoError(t, err)
		require.True(t, again.Owner)
		require.Equal(t, authorityContactID, again.ContactID)
	})
}
func TestMemberRoomAuthorityDenials(t *testing.T) {
	cases := map[string]func(*authoritySeed){
		"space_inactive":           func(s *authoritySeed) { s.space.Data.Status = dbmodels.StatusArchived },
		"user_inactive":            func(s *authoritySeed) { s.user.Data.Status = dbmodels.StatusArchived },
		"merged_user":              func(s *authoritySeed) { s.user.Data.MergedIntoUserID = "other" },
		"contact_inactive":         func(s *authoritySeed) { s.contact.Data.Status = dbmodels.StatusArchived },
		"contact_rebound":          func(s *authoritySeed) { s.contact.Data.UserID = "other" },
		"space_membership_missing": func(s *authoritySeed) { s.space.Data.UserIDs = nil },
		"user_membership_missing":  func(s *authoritySeed) { s.user.Data.SpaceIDs = nil },
		"user_brief_missing":       func(s *authoritySeed) { s.user.Data.Spaces = nil },
		"user_contact_wrong":       func(s *authoritySeed) { s.user.Data.Spaces[string(authoritySpaceID)].UserContactID = "other" },
		"user_member_missing":      func(s *authoritySeed) { s.user.Data.Spaces[string(authoritySpaceID)].Roles = []string{"owner"} },
		"module_brief_missing":     func(s *authoritySeed) { s.module.Data.Contacts = nil },
		"module_brief_rebound":     func(s *authoritySeed) { s.module.Data.Contacts[authorityContactID].UserID = "other" },
		"member_copy_conflict":     func(s *authoritySeed) { s.module.Data.Contacts[authorityContactID].Roles = nil },
		"membership_epoch_bad":     func(s *authoritySeed) { s.contact.Data.MembershipGeneration = "bad epoch" },
		"binding_epoch_bad":        func(s *authoritySeed) { s.contact.Data.BindingGeneration = "bad epoch" },
		"duplicate_brief": func(s *authoritySeed) {
			b := *s.module.Data.Contacts[authorityContactID]
			s.module.Data.Contacts["duplicate"] = &b
		},
		"invalid_brief_key": func(s *authoritySeed) {
			b := s.module.Data.Contacts[authorityContactID]
			s.module.Data.Contacts = map[string]*briefs4contactus.ContactBrief{"bad/id": b}
		},
	}
	for _, source := range []string{"user", "contact", "module"} {
		for _, role := range []string{"excluded", "ex-member"} {
			cases[source+"_"+role] = func(s *authoritySeed) {
				switch source {
				case "user":
					s.user.Data.Spaces[string(authoritySpaceID)].Roles = append(s.user.Data.Spaces[string(authoritySpaceID)].Roles, role)
				case "contact":
					s.contact.Data.Roles = append(s.contact.Data.Roles, role)
				case "module":
					s.module.Data.Contacts[authorityContactID].Roles = append(s.module.Data.Contacts[authorityContactID].Roles, role)
				}
			}
		}
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			db := sneatcoretesting.NewMemoryDB()
			s := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
			if name != "user_brief_missing" && name != "user_membership_missing" {
				mutate(s)
			}
			s.insert(t, db)
			got, err := memberRoomRead(t, db, func(session *memberRoomSession) {
				if name == "user_brief_missing" || name == "user_membership_missing" {
					session.afterMulti = func(records []record.Record) {
						u := records[1].Data().(*dbo4userus.UserDbo)
						if name == "user_brief_missing" {
							u.Spaces = nil
						} else {
							u.SpaceIDs = nil
						}
					}
				}
			})
			require.ErrorIs(t, err, ErrMemberRoomAuthorityDenied)
			require.Zero(t, got)
		})
	}
}
func TestMemberRoomAuthorityActualDuplicates(t *testing.T) {
	for _, status := range []string{dbmodels.StatusActive, dbmodels.StatusArchived} {
		t.Run(status, func(t *testing.T) {
			db := sneatcoretesting.NewMemoryDB()
			s := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
			s.insert(t, db)
			duplicate := NewContactEntry(authoritySpaceID, "orphan")
			*duplicate.Data = *s.contact.Data
			duplicate.Data.Status = status
			require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error { return tx.Insert(ctx, duplicate.Record) }))
			got, err := memberRoomRead(t, db, nil)
			require.ErrorIs(t, err, ErrMemberRoomAuthorityDenied)
			require.Zero(t, got)
		})
	}
}
func TestMemberRoomAuthorityNonmember(t *testing.T) {
	for _, mode := range []string{"no_contact", "contact", "partial_user", "partial_space", "privilege_without_member"} {
		t.Run(mode, func(t *testing.T) {
			db := sneatcoretesting.NewMemoryDB()
			s := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
			s.user.Data.SpaceIDs = nil
			s.user.Data.Spaces = nil
			s.space.Data.UserIDs = nil
			s.contact.Data.Roles = nil
			s.module.Data.Contacts[authorityContactID].Roles = nil
			if mode == "no_contact" {
				s.module.Data.Contacts = nil
				s.contact.Data.UserID = "other"
			}

			if mode == "partial_space" {
				s.space.Data.UserIDs = []string{authorityUserID}
			}
			if mode == "privilege_without_member" {
				s.contact.Data.Roles = []string{"owner"}
				s.module.Data.Contacts[authorityContactID].Roles = []string{"owner"}
			}
			s.insert(t, db)
			got, err := memberRoomRead(t, db, func(session *memberRoomSession) {
				if mode == "partial_user" {
					session.afterMulti = func(records []record.Record) {
						records[1].Data().(*dbo4userus.UserDbo).SpaceIDs = []string{string(authoritySpaceID)}
					}
				}
			})
			if mode == "no_contact" || mode == "contact" {
				require.NoError(t, err)
				require.False(t, got.Member)
				if mode == "contact" {
					require.Equal(t, authorityContactID, got.ContactID)
				}
			} else {
				require.ErrorIs(t, err, ErrMemberRoomAuthorityDenied)
				require.Zero(t, got)
			}
		})
	}
}
func TestMemberRoomAuthoritySessionErrors(t *testing.T) {
	boom := errors.New("storage unavailable")
	for _, point := range []string{"multi", "get", "query"} {
		for _, cause := range []error{boom, record.ErrRecordNotFound} {
			t.Run(fmt.Sprint(point, cause), func(t *testing.T) {
				db := sneatcoretesting.NewMemoryDB()
				s := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
				s.insert(t, db)
				wrapped := fmt.Errorf("operation: %w", cause)
				got, err := memberRoomRead(t, db, func(session *memberRoomSession) {
					switch point {
					case "multi":
						session.multiErr = wrapped
					case "get":
						session.getErr = wrapped
					case "query":
						session.queryErr = wrapped
					}
				})
				require.ErrorIs(t, err, cause)
				require.Zero(t, got)
			})
		}
	}
	for absent := 1; absent <= 4; absent++ {
		t.Run(fmt.Sprint("absent", absent), func(t *testing.T) {
			db := sneatcoretesting.NewMemoryDB()
			s := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
			s.insert(t, db)
			got, err := memberRoomRead(t, db, func(session *memberRoomSession) { session.absent = absent })
			require.ErrorIs(t, err, ErrMemberRoomAuthorityDenied)
			require.Zero(t, got)
		})
	}
	for _, rows := range [][]record.Record{nil, {NewContactEntry(authoritySpaceID, "wrong").Record}, {NewContactEntry("other", authorityContactID).Record}} {
		t.Run(fmt.Sprint("rows", rows), func(t *testing.T) {
			db := sneatcoretesting.NewMemoryDB()
			s := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
			s.insert(t, db)
			got, err := memberRoomRead(t, db, func(session *memberRoomSession) { session.replaceRows = true; session.rows = slices.Clone(rows) })
			require.ErrorIs(t, err, ErrMemberRoomAuthorityDenied)
			require.Zero(t, got)
		})
	}
}
func TestMemberRoomAuthorityInvalidIdentity(t *testing.T) {
	for _, uid := range []string{"", " user", "user ", "user/name", "user\\name"} {
		got, err := ReadMemberRoomAuthority(context.Background(), &memberRoomSession{}, authoritySpaceID, uid)
		require.ErrorIs(t, err, ErrMemberRoomAuthorityDenied)
		require.Zero(t, got)
	}
	got, err := ReadMemberRoomAuthority(context.Background(), nil, authoritySpaceID, authorityUserID)
	require.ErrorIs(t, err, ErrMemberRoomAuthorityDenied)
	require.Zero(t, got)
	got, err = ReadMemberRoomAuthority(context.Background(), &memberRoomSession{}, "", authorityUserID)
	require.ErrorIs(t, err, ErrMemberRoomAuthorityDenied)
	require.Zero(t, got)
}

func TestMemberRoomAuthorityQueryScopeAndDetachment(t *testing.T) {
	db := sneatcoretesting.NewMemoryDB()
	s := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
	s.contact.Data.MembershipGeneration = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	s.contact.Data.BindingGeneration = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	s.insert(t, db)
	otherUser := NewContactEntry(authoritySpaceID, "unrelated")
	*otherUser.Data = *s.contact.Data
	otherUser.Data.UserID = "unrelated_user"
	otherSpace := NewContactEntry("other_space", authorityContactID)
	*otherSpace.Data = *s.contact.Data
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.InsertMulti(ctx, []record.Record{otherUser.Record, otherSpace.Record})
	}))
	got, err := memberRoomRead(t, db, func(session *memberRoomSession) {
		session.afterMulti = func(records []record.Record) {
			records[2].Data().(*dbo4contactus.ContactusSpaceDbo).Contacts["nil_brief"] = nil
		}
	})
	require.NoError(t, err)
	require.Equal(t, MemberRoomAuthority{ContactID: authorityContactID, Member: true}, got)
	// The projection has no slices, maps, DBOs or shared mutable role state.
	s.contact.Data.Roles = append(s.contact.Data.Roles, "admin")
	require.False(t, got.Admin)
}
