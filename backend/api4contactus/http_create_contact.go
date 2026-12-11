package api4contactus

import (
	"net/http"

	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/contactus/backend/facade4contactus"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/apicore/verify"
	"github.com/sneat-co/sneat-go-core/facade"
)

// httpPostCreateContact DTO
func httpPostCreateContact(w http.ResponseWriter, r *http.Request) {
	// The client body type refuses person.userID while decoding (finding F9).
	var request dto4contactus.ClientCreateContactRequest
	apicore.HandleAuthenticatedRequestWithBody(w, r, &request, verify.DefaultJsonWithAuthRequired, http.StatusCreated,
		func(ctx facade.ContextWithUser) (any, error) {
			return facade4contactus.CreateContact(ctx, false, request.CreateContactRequest)
		})
}
