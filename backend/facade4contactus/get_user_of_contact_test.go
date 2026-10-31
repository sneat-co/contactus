package facade4contactus

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/dalgo/mocks/mock_dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/appuser"
	"go.uber.org/mock/gomock"
)

type mockUserAccountsProvider struct {
	userID  string
	account *appuser.AccountKey
	err     error
}

func (m mockUserAccountsProvider) GetUserID() string { return m.userID }
func (m mockUserAccountsProvider) GetAccount(provider, app string) (*appuser.AccountKey, error) {
	return m.account, m.err
}

type mockQueryDB struct {
	dal.DB
	records  []record.Record
	queryErr error
}

// Adapter identifies this query fixture as a non-Firestore unit-test backend.
// Core's provider boundary must still inspect it before resolving any read.
func (m mockQueryDB) Adapter() dal.Adapter { return dal.NewAdapter("contactus-unit-test", "0") }

func (m mockQueryDB) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	if m.queryErr != nil {
		return nil, m.queryErr
	}
	if qWithInto, ok := query.(interface{ IntoRecord() record.Record }); ok {
		_ = qWithInto.IntoRecord()
	}
	if len(m.records) == 0 {
		return dal.EmptyReader{}, nil
	}
	return dal.NewRecordsReader(m.records), nil
}

func TestGetUserOfContact(t *testing.T) {
	t.Run("by_userID", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		backend := mock_dal.NewMockBackend(ctrl)
		backend.EXPECT().Adapter().Return(dal.NewAdapter("contactus-unit-test", "0")).Times(1)
		backend.EXPECT().Get(gomock.Any(), gomock.Any()).Return(nil)
		db := dal.NewDB(backend)
		testCtx := facade.WithSneatDBProvider(context.Background(), func(ctx context.Context) (dal.DB, error) {
			return db, nil
		})
		contact := &briefs4contactus.ContactBrief{
			WithUserID: dbmodels.WithUserID{
				UserID: "user1",
			},
		}
		gotUser, err := GetUserOfContact(testCtx, contact, "telegram", "")
		require.NoError(t, err)
		require.Equal(t, "user1", gotUser.ID)
	})

	t.Run("db error", func(t *testing.T) {
		testCtx := facade.WithSneatDBProvider(context.Background(), func(ctx context.Context) (dal.DB, error) {
			return nil, errors.New("db provider error")
		})
		_, err := GetUserOfContact(testCtx, mockUserAccountsProvider{}, "telegram", "")
		require.Error(t, err)
		require.Contains(t, err.Error(), "db provider error")
	})

	t.Run("get account error", func(t *testing.T) {
		db := mockQueryDB{}
		testCtx := facade.WithSneatDBProvider(context.Background(), func(ctx context.Context) (dal.DB, error) {
			return db, nil
		})
		provider := mockUserAccountsProvider{err: errors.New("account fetch error")}
		_, err := GetUserOfContact(testCtx, provider, "telegram", "")
		require.Error(t, err)
		require.Contains(t, err.Error(), "account fetch error")
	})

	t.Run("nil account returns empty user", func(t *testing.T) {
		db := mockQueryDB{}
		testCtx := facade.WithSneatDBProvider(context.Background(), func(ctx context.Context) (dal.DB, error) {
			return db, nil
		})
		provider := mockUserAccountsProvider{account: nil}
		gotUser, err := GetUserOfContact(testCtx, provider, "telegram", "")
		require.NoError(t, err)
		require.Empty(t, gotUser.ID)
	})

	t.Run("query error", func(t *testing.T) {
		db := mockQueryDB{queryErr: errors.New("query failed")}
		testCtx := facade.WithSneatDBProvider(context.Background(), func(ctx context.Context) (dal.DB, error) {
			return db, nil
		})
		provider := mockUserAccountsProvider{
			account: &appuser.AccountKey{Provider: "telegram", ID: "123"},
		}
		_, err := GetUserOfContact(testCtx, provider, "telegram", "")
		require.Error(t, err)
		require.Contains(t, err.Error(), "query failed")
	})

	t.Run("0 records found returns empty user", func(t *testing.T) {
		db := mockQueryDB{records: nil}
		testCtx := facade.WithSneatDBProvider(context.Background(), func(ctx context.Context) (dal.DB, error) {
			return db, nil
		})
		provider := mockUserAccountsProvider{
			account: &appuser.AccountKey{Provider: "telegram", ID: "123"},
		}
		gotUser, err := GetUserOfContact(testCtx, provider, "telegram", "")
		require.NoError(t, err)
		require.Empty(t, gotUser.ID)
	})

	t.Run("1 record found returns user", func(t *testing.T) {
		r1 := record.NewRecordWithData(record.NewKeyWithID(dbo4userus.UsersCollection, "u1"), new(dbo4userus.UserDbo))
		db := mockQueryDB{records: []record.Record{r1}}
		testCtx := facade.WithSneatDBProvider(context.Background(), func(ctx context.Context) (dal.DB, error) {
			return db, nil
		})
		provider := mockUserAccountsProvider{
			account: &appuser.AccountKey{Provider: "telegram", ID: "123"},
		}
		gotUser, err := GetUserOfContact(testCtx, provider, "telegram", "")
		require.NoError(t, err)
		require.Equal(t, "u1", gotUser.ID)
	})

	t.Run("multiple records found returns ErrTooManuUsersFound", func(t *testing.T) {
		r1 := record.NewRecordWithData(record.NewKeyWithID(dbo4userus.UsersCollection, "u1"), new(dbo4userus.UserDbo))
		r2 := record.NewRecordWithData(record.NewKeyWithID(dbo4userus.UsersCollection, "u2"), new(dbo4userus.UserDbo))
		db := mockQueryDB{records: []record.Record{r1, r2}}
		testCtx := facade.WithSneatDBProvider(context.Background(), func(ctx context.Context) (dal.DB, error) {
			return db, nil
		})
		provider := mockUserAccountsProvider{
			account: &appuser.AccountKey{Provider: "telegram", ID: "123"},
		}
		_, err := GetUserOfContact(testCtx, provider, "telegram", "")
		require.Error(t, err)
		require.ErrorIs(t, err, ErrTooManuUsersFound)
	})
}
