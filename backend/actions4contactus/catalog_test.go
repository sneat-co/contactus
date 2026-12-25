package actions4contactus

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	"github.com/sneat-co/sneat-go-core/convo/convoruntime"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

type fakeService struct {
	contacts  []contract4contactus.Contact
	deleted   []string
	createErr error
	listErr   error
	deleteErr error
}

func (s *fakeService) CreateContact(_ context.Context, request contract4contactus.CreateContactRequest) (contract4contactus.Contact, error) {
	if s.createErr != nil {
		return contract4contactus.Contact{}, s.createErr
	}
	contact := contract4contactus.Contact{ID: fmt.Sprintf("contact-%d", len(s.contacts)+1), Name: request.Name}
	s.contacts = append(s.contacts, contact)
	return contact, nil
}

func (s *fakeService) ListContacts(context.Context, string) ([]contract4contactus.Contact, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	return s.contacts, nil
}

func (s *fakeService) DeleteContact(_ context.Context, _ string, contactID string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	s.deleted = append(s.deleted, contactID)
	return nil
}

func testContext() convoruntime.ContextWithUser {
	return convoruntime.NewContextWithUserID(context.Background(), "user1")
}

func TestCatalogUsesInjectedService(t *testing.T) {
	service := &fakeService{}
	catalog := Catalog(service)
	ctx := testContext()
	spaceID := coretypes.SpaceID("space1")

	created, err := catalog.Actions[0].Execute(ctx, spaceID, map[string]any{"name": "Jane Doe", "email": "jane@example.com"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if !strings.Contains(created.Summary, "Jane Doe") || created.Data.(map[string]any)["contactID"] == "" {
		t.Fatalf("unexpected create result: %#v", created)
	}

	listed, err := catalog.Actions[1].Execute(ctx, spaceID, nil)
	if err != nil || !strings.Contains(listed.Summary, "Jane Doe") {
		t.Fatalf("list result = %#v, %v", listed, err)
	}

	resolved, prompt, err := catalog.Actions[2].Resolve(ctx, spaceID, map[string]any{"name": "jane"})
	if err != nil || resolved["contactID"] == "" || !strings.Contains(prompt, "Jane Doe") {
		t.Fatalf("resolve = %#v, %q, %v", resolved, prompt, err)
	}
	deleted, err := catalog.Actions[2].Execute(ctx, spaceID, resolved)
	if err != nil || !strings.Contains(deleted.Summary, "Deleted contact") || len(service.deleted) != 1 {
		t.Fatalf("delete = %#v, %v; deleted=%v", deleted, err, service.deleted)
	}
}

func TestCatalogClarifiesAndPropagatesServiceErrors(t *testing.T) {
	service := &fakeService{contacts: []contract4contactus.Contact{
		{ID: "1", Name: "Jane Doe"},
		{ID: "2", Name: "Jane Smith"},
	}}
	catalog := Catalog(service)
	ctx := testContext()
	spaceID := coretypes.SpaceID("space1")

	if _, _, err := catalog.Actions[2].Resolve(ctx, spaceID, map[string]any{}); err == nil {
		t.Fatal("missing contact name should clarify")
	}
	if _, _, err := catalog.Actions[2].Resolve(ctx, spaceID, map[string]any{"name": "nobody"}); err == nil {
		t.Fatal("unknown contact should clarify")
	}
	if _, _, err := catalog.Actions[2].Resolve(ctx, spaceID, map[string]any{"name": "jane"}); err == nil {
		t.Fatal("ambiguous contact should clarify")
	}
	if _, err := catalog.Actions[2].Execute(ctx, spaceID, map[string]any{}); err == nil {
		t.Fatal("missing contact ID should clarify")
	}

	service.createErr = errors.New("create unavailable")
	if _, err := catalog.Actions[0].Execute(ctx, spaceID, map[string]any{"name": "Jane Doe"}); !errors.Is(err, service.createErr) {
		t.Fatalf("create error = %v", err)
	}
	service.listErr = errors.New("list unavailable")
	if _, err := catalog.Actions[1].Execute(ctx, spaceID, nil); !errors.Is(err, service.listErr) {
		t.Fatalf("list error = %v", err)
	}
	service.listErr = nil
	service.deleteErr = errors.New("delete unavailable")
	if _, err := catalog.Actions[2].Execute(ctx, spaceID, map[string]any{"contactID": "1"}); !errors.Is(err, service.deleteErr) {
		t.Fatalf("delete error = %v", err)
	}
}

func TestCatalogFailsClosedWithoutService(t *testing.T) {
	original := configuredService
	configuredService = unconfiguredService{}
	defer func() { configuredService = original }()

	_, err := Catalog().Actions[0].Execute(testContext(), "space1", map[string]any{"name": "Jane Doe"})
	if !errors.Is(err, errServiceNotConfigured) {
		t.Fatalf("error = %v, want unconfigured-service error", err)
	}
}

func TestConfigureServiceBindsDefaultCatalog(t *testing.T) {
	original := configuredService
	defer func() { configuredService = original }()

	service := &fakeService{}
	ConfigureService(service)
	_, err := Catalog().Actions[0].Execute(testContext(), "space1", map[string]any{"name": "Jane Doe"})
	if err != nil {
		t.Fatalf("create through configured service: %v", err)
	}
	if len(service.contacts) != 1 {
		t.Fatalf("created contacts = %d, want 1", len(service.contacts))
	}
}

func TestConfigureServiceRejectsNil(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected nil service to panic")
		}
	}()
	ConfigureService(nil)
}

func TestCatalogAdditionalCoverage(t *testing.T) {
	ctx := testContext()
	spaceID := coretypes.SpaceID("space1")

	// 1. unconfiguredService.ListContacts and DeleteContact
	unconf := unconfiguredService{}
	if _, err := unconf.ListContacts(ctx, "space1"); !errors.Is(err, errServiceNotConfigured) {
		t.Fatalf("expected errServiceNotConfigured, got %v", err)
	}
	if err := unconf.DeleteContact(ctx, "space1", "c1"); !errors.Is(err, errServiceNotConfigured) {
		t.Fatalf("expected errServiceNotConfigured, got %v", err)
	}

	// 2. executeList with 0 contacts (line 156)
	service := &fakeService{contacts: nil}
	catalog := Catalog(service)
	res, err := catalog.Actions[1].Execute(ctx, spaceID, nil)
	if err != nil || res.Summary != "You have no contacts in this space yet." {
		t.Fatalf("expected no contacts summary, got: %#v, err: %v", res, err)
	}

	// 3. resolveDelete with explicit contactID already provided (line 168)
	args, prompt, err := catalog.Actions[2].Resolve(ctx, spaceID, map[string]any{"contactID": "c123"})
	if err != nil || prompt != "Delete this contact?" || args["contactID"] != "c123" {
		t.Fatalf("resolve with contactID failed: args=%#v, prompt=%q, err=%v", args, prompt, err)
	}

	// 4. resolveDelete when service.ListContacts returns error (line 176)
	service.listErr = errors.New("list failure")
	if _, _, err := catalog.Actions[2].Resolve(ctx, spaceID, map[string]any{"name": "Alice"}); err == nil {
		t.Fatal("expected error from resolveDelete when ListContacts fails")
	}

	// 5. executeDelete with empty name fallback to contactID (line 210)
	service.listErr = nil
	delRes, err := catalog.Actions[2].Execute(ctx, spaceID, map[string]any{"contactID": "c123"})
	if err != nil || delRes.Summary != "Deleted contact c123." {
		t.Fatalf("expected 'Deleted contact c123.', got: %#v, err: %v", delRes, err)
	}
}
