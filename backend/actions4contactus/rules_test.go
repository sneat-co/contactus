package actions4contactus

// Pure tests of the deterministic interpretation grammar (rules.go): a
// phrasing must resolve to the right typed action call with no runtime, no
// database and no service. Contactus's rules used to be exercised only
// indirectly through sneat-go-core/convo/convollm/llmmock's shared grammar; now
// that this package owns them, they need their own direct coverage.

import (
	"testing"
	"time"

	"github.com/sneat-co/sneat-go-core/convospec"
)

// matchDeclarativeRule mirrors the mock engine's declarative pass: it tries
// each Rule against the already-normalized text and returns the first match.
func matchDeclarativeRule(t *testing.T, text string) (string, map[string]any) {
	t.Helper()
	defs := map[string]convospec.ActionDef{createDef.ID: createDef, listDef.ID: listDef, deleteDef.ID: deleteDef}
	normalized := convospec.NormalizeText(text)
	for _, rule := range Rules {
		def, ok := defs[rule.ActionID]
		if !ok {
			t.Fatalf("rule names undeclared action %s", rule.ActionID)
		}
		if args, matched := rule.Match(normalized, def); matched {
			return rule.ActionID, args
		}
	}
	return "", nil
}

func TestDeclarativeRulesMatchListAndDelete(t *testing.T) {
	for _, tt := range []struct {
		text       string
		wantAction string
		wantArgs   map[string]any
	}{
		{"list my contacts", listDef.ID, map[string]any{}},
		{"list contacts", listDef.ID, map[string]any{}},
		{"show my contacts", listDef.ID, map[string]any{}},
		{"what are my contacts?", listDef.ID, map[string]any{}},
		// The deleted name stays exactly as captured — this rule has no
		// title() transform, so a $n substitution suffices and it stays
		// declarative.
		{"delete contact john smith", deleteDef.ID, map[string]any{"name": "john smith"}},
		{"remove contact john smith", deleteDef.ID, map[string]any{"name": "john smith"}},
	} {
		t.Run(tt.text, func(t *testing.T) {
			actionID, args := matchDeclarativeRule(t, tt.text)
			if actionID != tt.wantAction {
				t.Fatalf("%q -> %s, want %s", tt.text, actionID, tt.wantAction)
			}
			for k, want := range tt.wantArgs {
				if got := args[k]; got != want {
					t.Errorf("%q arg %s = %#v, want %#v", tt.text, k, got, want)
				}
			}
		})
	}
}

func TestDeclarativeRulesDoNotClaimUnrelatedText(t *testing.T) {
	for _, text := range []string{"add contact jane doe", "hello there", "what is my balance?"} {
		if actionID, _ := matchDeclarativeRule(t, text); actionID != "" {
			t.Errorf("%q unexpectedly matched a declarative rule (%s)", text, actionID)
		}
	}
}

func TestRuleCreateContactPlainName(t *testing.T) {
	calls, matched := ruleCreateContact(convospec.NormalizeText("add contact jane doe"), time.Time{})
	if !matched || len(calls) != 1 {
		t.Fatalf(`"add contact jane doe" matched=%v calls=%#v`, matched, calls)
	}
	call := calls[0]
	if call.ActionID != "contacts.create" {
		t.Fatalf("actionID = %s, want contacts.create", call.ActionID)
	}
	if call.Args["name"] != "Jane Doe" {
		t.Errorf("name = %#v, want %q", call.Args["name"], "Jane Doe")
	}
	if _, has := call.Args["phone"]; has {
		t.Errorf("phone should be absent, got %#v", call.Args["phone"])
	}
	if _, has := call.Args["email"]; has {
		t.Errorf("email should be absent, got %#v", call.Args["email"])
	}
}

func TestRuleCreateContactAcceptsAddToContactsPhrasing(t *testing.T) {
	calls, matched := ruleCreateContact(convospec.NormalizeText("add jane doe to my contacts"), time.Time{})
	if !matched || len(calls) != 1 || calls[0].Args["name"] != "Jane Doe" {
		t.Fatalf(`"add jane doe to my contacts" matched=%v calls=%#v`, matched, calls)
	}
}

// Phone is an independent optional sub-match out of the same free-text tail
// — one of the reasons this rule needs RuleFunc's several-values derivation
// rather than a single $n capture.
func TestRuleCreateContactExtractsPhone(t *testing.T) {
	calls, matched := ruleCreateContact(convospec.NormalizeText("add contact jane doe +1 555 123 4567"), time.Time{})
	if !matched || len(calls) != 1 {
		t.Fatalf(`matched=%v calls=%#v`, matched, calls)
	}
	call := calls[0]
	if call.Args["name"] != "Jane Doe" {
		t.Errorf("name = %#v, want %q", call.Args["name"], "Jane Doe")
	}
	if call.Args["phone"] != "+1 555 123 4567" {
		t.Errorf("phone = %#v, want %q", call.Args["phone"], "+1 555 123 4567")
	}
	if _, has := call.Args["email"]; has {
		t.Errorf("email should be absent, got %#v", call.Args["email"])
	}
}

// Email extraction must work through the REAL pipeline, normalization included.
// It used not to: NormalizeText only kept a '.' between two DIGITS, so
// "jane@example.com" arrived as "jane@example com" and this rule never saw a dot
// to match — the email arg was unreachable via HandleText even though the regex
// itself was correct. convospec now keeps a '.' between any two alphanumerics,
// and this test normalizes its input exactly as the engine does, so the path
// cannot silently become unreachable again.
func TestRuleCreateContactExtractsEmailThroughNormalization(t *testing.T) {
	calls, matched := ruleCreateContact(
		convospec.NormalizeText("add contact jane doe jane@example.com"), time.Time{})
	if !matched || len(calls) != 1 {
		t.Fatalf(`matched=%v calls=%#v`, matched, calls)
	}
	call := calls[0]
	if call.Args["name"] != "Jane Doe" {
		t.Errorf("name = %#v, want %q", call.Args["name"], "Jane Doe")
	}
	if call.Args["email"] != "jane@example.com" {
		t.Errorf("email = %#v, want %q", call.Args["email"], "jane@example.com")
	}
}

// When the free text is entirely consumed by phone/email extraction, there is
// no name left — the rule must fall back to a clarify call rather than a
// malformed contacts.create with an empty name.
func TestRuleCreateContactClarifiesWhenNameIsFullyConsumed(t *testing.T) {
	calls, matched := ruleCreateContact(convospec.NormalizeText("add contact +1 555 123 4567"), time.Time{})
	if !matched || len(calls) != 1 {
		t.Fatalf(`matched=%v calls=%#v`, matched, calls)
	}
	if calls[0].ActionID != "clarify" || calls[0].Args["question"] != "What is the contact's name?" {
		t.Errorf("calls = %#v, want a clarify asking for the name", calls)
	}
}

func TestRuleCreateContactDoesNotMatchUnrelatedText(t *testing.T) {
	for _, text := range []string{"list my contacts", "delete contact jane doe", "hello there", ""} {
		if _, matched := ruleCreateContact(convospec.NormalizeText(text), time.Time{}); matched {
			t.Errorf("%q must not match ruleCreateContact", text)
		}
	}
}

func TestTitleCapitalizesEachWord(t *testing.T) {
	if got := title("jane doe"); got != "Jane Doe" {
		t.Errorf("title() = %q, want %q", got, "Jane Doe")
	}
}

func TestTitleOfNonLatinWords(t *testing.T) {
	if got, want := title("élodie šimkus"), "Élodie Šimkus"; got != want {
		t.Errorf("title() = %q, want %q", got, want)
	}
}
