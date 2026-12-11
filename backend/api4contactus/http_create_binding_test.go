package api4contactus

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/apicore/httpmock"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/sneatauth"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

// Finding F9: the create routes refuse a client-supplied user binding while
// decoding the body, as a client error, before any facade runs.
func TestCreateRoutes_RefuseClientUserBinding(t *testing.T) {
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
	origCreateMember := createMember
	defer func() { createMember = origCreateMember }()
	createMember = func(ctx facade.ContextWithUser, request dal4contactus.CreateMemberRequest) (dal4contactus.ContactEntry, error) {
		t.Fatal("createMember must not be called for a refused body")
		return dal4contactus.ContactEntry{}, nil
	}

	person := map[string]any{"type": "person", "status": "active", "gender": "unknown", "ageGroup": "unknown",
		"names": map[string]any{"firstName": "New"}, "userID": "user2"}
	for _, tc := range []struct {
		name    string
		path    string
		handler http.HandlerFunc
		body    any
	}{
		{"create_contact", "/v0/contactus/create_contact", httpPostCreateContact,
			map[string]any{"spaceID": "unittest", "status": "active", "type": "person", "person": person}},
		{"create_member", "/v0/contactus/create_member", httpPostCreateMember,
			map[string]any{"spaceID": "unittest", "type": "person", "status": "active", "gender": "unknown", "ageGroup": "unknown",
				"names": map[string]any{"firstName": "New"}, "userID": "user2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httpmock.NewPostJSONRequest(http.MethodPost, tc.path, tc.body)
			req.Host = "localhost"
			tc.handler(w, req)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 Bad Request, got %d: %s", w.Code, w.Body.String())
			}
		})
	}
}
