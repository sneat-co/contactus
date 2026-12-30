package api4contactus

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/apicore/httpmock"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/sneatauth"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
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
