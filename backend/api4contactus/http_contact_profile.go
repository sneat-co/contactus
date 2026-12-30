package api4contactus

import (
	"net/http"

	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/contactus/backend/facade4contactus"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/apicore/verify"
	"github.com/sneat-co/sneat-go-core/facade"
)

func httpGetContactProfile(w http.ResponseWriter, r *http.Request) {
	var request dto4contactus.ContactProfileRequest
	apicore.HandleAuthenticatedRequestWithBody(w, r, &request, verify.DefaultJsonWithAuthRequired, http.StatusOK,
		func(ctx facade.ContextWithUser) (any, error) {
			return facade4contactus.GetWebContactProfile(ctx, request)
		})
}

func httpSaveContactProfile(w http.ResponseWriter, r *http.Request) {
	var request dto4contactus.WebContactProfileEdit
	apicore.HandleAuthenticatedRequestWithBody(w, r, &request, verify.DefaultJsonWithAuthRequired, http.StatusOK,
		func(ctx facade.ContextWithUser) (any, error) {
			return facade4contactus.SaveWebContactProfile(ctx, request)
		})
}
