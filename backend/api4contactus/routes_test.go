package api4contactus

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/apicore/httpmock"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatauth"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
)

func TestRegisterHttpRoutes(t *testing.T) {
	routes := make(map[string]http.HandlerFunc)
	RegisterHttpRoutes(func(method, path string, handler http.HandlerFunc) {
		routes[method+" "+path] = handler
	})

	expected := []string{
		"POST /v0/contactus/create_contact",
		"DELETE /v0/contactus/delete_contact",
		"POST /v0/contactus/set_contacts_status",
		"POST /v0/contactus/update_contact",
		"POST /v0/contactus/get_contact_profile",
		"POST /v0/contactus/save_contact_profile",
		"POST /v0/contactus/archive_contact",
		"POST /v0/contactus/create_member",
		"POST /v0/contactus/remove_space_member",
		"POST /v0/contactus/add_contact_comm_channel",
		"POST /v0/contactus/update_contact_comm_channel",
		"POST /v0/contactus/delete_contact_comm_channel",
	}

	for _, route := range expected {
		if _, ok := routes[route]; !ok {
			t.Errorf("missing route: %s", route)
		}
	}
}

func TestHttpHandlers(t *testing.T) {
	memDB := sneatcoretesting.NewMemoryDB()
	facade.SetDefaultSneatDBProvider(func(ctx context.Context) (dal.DB, error) {
		return memDB, nil
	})
	defer func() {
		apicore.GetAuthTokenFromHttpRequest = nil
	}()
	apicore.GetAuthTokenFromHttpRequest = func(r *http.Request, authRequired bool) (*sneatauth.Token, error) {
		return &sneatauth.Token{UID: "user1"}, nil
	}

	handlers := []struct {
		name    string
		method  string
		path    string
		handler http.HandlerFunc
		body    any
	}{
		{
			name:    "httpPostCreateContact",
			method:  http.MethodPost,
			path:    "/v0/contactus/create_contact",
			handler: httpPostCreateContact,
			body:    map[string]any{"spaceID": "unittest", "status": "active", "type": "company", "company": map[string]any{"title": "Acme", "countryID": "IE"}},
		},
		{
			name:    "httpDeleteContact",
			method:  http.MethodDelete,
			path:    "/v0/contactus/delete_contact",
			handler: httpDeleteContact,
			body:    map[string]any{"spaceID": "unittest", "contactID": "c1"},
		},
		{
			name:    "httpSetContactStatus",
			method:  http.MethodPost,
			path:    "/v0/contactus/set_contacts_status",
			handler: httpSetContactStatus,
			body:    map[string]any{"spaceID": "unittest", "contactIDs": []string{"c1"}, "status": "active"},
		},
		{
			name:    "httpUpdateContact",
			method:  http.MethodPost,
			path:    "/v0/contactus/update_contact",
			handler: httpUpdateContact,
			body:    map[string]any{"spaceID": "unittest", "contactID": "c1", "gender": "male"},
		},
		{
			name:    "httpGetContactProfile",
			method:  http.MethodPost,
			path:    "/v0/contactus/get_contact_profile",
			handler: httpGetContactProfile,
			body:    map[string]any{"spaceID": "unittest", "contactID": "c1"},
		},
		{
			name:    "httpSaveContactProfile",
			method:  http.MethodPost,
			path:    "/v0/contactus/save_contact_profile",
			handler: httpSaveContactProfile,
			body:    map[string]any{"spaceID": "unittest", "contactID": "c1", "expectedRevision": 0, "changes": map[string]string{"firstName": "New"}},
		},
		{
			name:    "httpPostArchiveContact",
			method:  http.MethodPost,
			path:    "/v0/contactus/archive_contact",
			handler: httpPostArchiveContact,
			body:    map[string]any{"spaceID": "unittest", "contactID": "c1"},
		},
		{
			name:    "httpAddContactCommChannel",
			method:  http.MethodPost,
			path:    "/v0/contactus/add_contact_comm_channel",
			handler: httpAddContactCommChannel,
			body:    map[string]any{"spaceID": "unittest", "contactID": "c1", "channelType": "email", "channelID": "a@b.com", "type": "personal"},
		},
		{
			name:    "httpUpdateContactCommChannel",
			method:  http.MethodPost,
			path:    "/v0/contactus/update_contact_comm_channel",
			handler: httpUpdateContactCommChannel,
			body:    map[string]any{"spaceID": "unittest", "contactID": "c1"},
		},
		{
			name:    "httpDeleteContactCommChannel",
			method:  http.MethodPost,
			path:    "/v0/contactus/delete_contact_comm_channel",
			handler: httpDeleteContactCommChannel,
			body:    map[string]any{"spaceID": "unittest", "contactID": "c1", "channelType": "email", "channelID": "a@b.com"},
		},
	}

	for _, tc := range handlers {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httpmock.NewPostJSONRequest(tc.method, tc.path, tc.body)
			req.Host = "localhost"
			tc.handler(w, req)
		})
	}
}

func TestHttpContactProfileContract(t *testing.T) {
	const spaceID = "unittest"
	const contactID = "person1"
	const userID = "user1"

	memDB := sneatcoretesting.NewMemoryDB()
	space := dbo4spaceus.NewSpaceEntry(spaceID)
	space.Data.Type = coretypes.SpaceTypeGroup
	space.Data.Title = "Test household"
	space.Data.Status = dbmodels.StatusActive
	space.Data.UserIDs = []string{userID}
	brief := &briefs4contactus.ContactBrief{
		Type:  briefs4contactus.ContactTypePerson,
		Names: &person.NameFields{FirstName: "Ada"},
	}
	brief.Roles = []string{const4contactus.SpaceMemberRoleChild}
	module := dal4contactus.NewContactusSpaceEntry(spaceID)
	module.Data.AddContact(contactID, brief)
	module.Data.UserIDs = []string{userID}
	contact := dal4contactus.NewContactEntry(spaceID, contactID)
	contact.Data.ContactBrief = *brief
	contact.Data.Status = dbmodels.StatusActive
	contact.Data.Version = 3

	require.NoError(t, memDB.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return dal.WithoutValidation(tx).InsertMulti(ctx, []record.Record{space.Record, module.Record, contact.Record})
	}))
	caller := userID
	previousAuth := apicore.GetAuthTokenFromHttpRequest
	t.Cleanup(func() { apicore.GetAuthTokenFromHttpRequest = previousAuth })
	apicore.GetAuthTokenFromHttpRequest = func(*http.Request, bool) (*sneatauth.Token, error) {
		return &sneatauth.Token{UID: caller}, nil
	}

	mux := http.NewServeMux()
	RegisterHttpRoutes(func(method, path string, handler http.HandlerFunc) {
		mux.HandleFunc(method+" "+path, handler)
	})
	call := func(path string, body map[string]any) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httpmock.NewPostJSONRequest(http.MethodPost, "/v0/contactus/"+path, body)
		r.Host = "localhost"
		mux.ServeHTTP(w, r.WithContext(facade.WithSneatDB(r.Context(), memDB)))
		return w
	}

	read := call("get_contact_profile", map[string]any{"spaceID": spaceID, "contactID": contactID})
	require.Equal(t, http.StatusOK, read.Code, read.Body.String())
	require.JSONEq(t, `{"id":"person1","title":"Ada","spaceID":"unittest","spaceTitle":"Test household","firstName":"Ada","lastName":"","nickname":"","revision":3,"fallbackTitle":"Contact"}`, read.Body.String())

	body := map[string]any{
		"spaceID": spaceID, "contactID": contactID, "expectedRevision": 2,
		"changes": map[string]string{"firstName": "New"},
	}
	stale := call("save_contact_profile", body)
	require.Equal(t, http.StatusConflict, stale.Code, stale.Body.String())
	require.Contains(t, stale.Body.String(), "the contact changed")

	body["expectedRevision"] = 3
	body["changes"] = map[string]string{"firstName": ""}
	invalid := call("save_contact_profile", body)
	require.Equal(t, http.StatusBadRequest, invalid.Code, invalid.Body.String())
	body["changes"] = map[string]string{"fullName": strings.Repeat("😀", 26)}
	overLength := call("save_contact_profile", body)
	require.Equal(t, http.StatusBadRequest, overLength.Code, overLength.Body.String())
	require.Contains(t, overLength.Body.String(), "fullName")
	body["contactID"] = "missing"
	missing := call("save_contact_profile", body)
	require.Equal(t, http.StatusNotFound, missing.Code, missing.Body.String())

	caller = "outsider"
	body["contactID"] = contactID
	forbidden := call("get_contact_profile", map[string]any{"spaceID": spaceID, "contactID": contactID})
	require.Equal(t, http.StatusForbidden, forbidden.Code, forbidden.Body.String())
	unauthorized := call("save_contact_profile", body)
	require.Equal(t, http.StatusUnauthorized, unauthorized.Code, unauthorized.Body.String())
}

func TestHttpPostRemoveSpaceMember(t *testing.T) {
	// 1. Auth failure
	defer func() {
		apicore.GetAuthTokenFromHttpRequest = nil
	}()
	apicore.GetAuthTokenFromHttpRequest = func(r *http.Request, authRequired bool) (*sneatauth.Token, error) {
		return nil, errors.New("unauthorized")
	}
	w1 := httptest.NewRecorder()
	req1 := httpmock.NewPostJSONRequest(http.MethodPost, "/v0/contactus/remove_space_member", map[string]any{"spaceID": "s1"})
	httpPostRemoveSpaceMember(w1, req1)
	if w1.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized, got %d: %s", w1.Code, w1.Body.String())
	}

	// Setup auth
	defer func() {
		apicore.GetAuthTokenFromHttpRequest = nil
	}()
	apicore.GetAuthTokenFromHttpRequest = func(r *http.Request, authRequired bool) (*sneatauth.Token, error) {
		return &sneatauth.Token{UID: "user1"}, nil
	}

	// 2. Decode body failure
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/v0/contactus/remove_space_member", bytes.NewReader([]byte("not valid json")))
	req2.Header.Set("Content-Type", "application/json")
	httpPostRemoveSpaceMember(w2, req2)
	if w2.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d", w2.Code)
	}

	// 3. Valid body
	w3 := httptest.NewRecorder()
	req3 := httpmock.NewPostJSONRequest(http.MethodPost, "/v0/contactus/remove_space_member", map[string]any{
		"spaceID":   "unittest",
		"contactID": "c1",
	})
	httpPostRemoveSpaceMember(w3, req3)
}
