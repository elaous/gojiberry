package components

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/elaous/gojiberry/auth/passkey/client"
	"github.com/elaous/gojiberry/i18n"
)

func TestExplainErrorKnowsThePasskeyCeremonyErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string // a phrase of the English message
	}{
		{"timed out", client.ErrTimedOut, "open for a minute"},
		{"not verified", fmt.Errorf("register: %w", client.ErrNotVerified), "could not verify that it is you"},
		{"cancelled", client.ErrCancelled, "closed or refused"},
		{"already registered", fmt.Errorf("add: %w", client.ErrAlreadyRegistered), "already has a passkey"},
		{"insecure page", client.ErrInsecureContext, "secure page"},
		{"unsupported authenticator", client.ErrUnsupportedAuthenticator, "cannot do what the page asked"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			info := ExplainError(c.err)
			if info.Kind != ErrKindPasskey || !strings.Contains(info.Message, c.want) {
				t.Fatalf("%q kind %q, want a passkey message with %q", info.Message, info.Kind, c.want)
			}
			if info.Details == "" {
				t.Error("the technical text must stay as details")
			}
		})
	}
	if info := ExplainError(errors.New("boom")); info.Kind != ErrKindUnknown {
		t.Errorf("kind %q", info.Kind)
	}
}

func TestEveryPasskeyErrorMessageIsInEveryPack(t *testing.T) {
	cat := i18n.Default()
	for _, id := range []string{"err.passkey.timedOut", "err.passkey.notVerified", "err.passkey.cancelled", "err.passkey.already", "err.passkey.insecure", "err.passkey.unsupported"} {
		for _, l := range []string{"de", "fr", "es"} {
			if got := cat.Text(l, id, "MISSING"); got == "MISSING" {
				t.Errorf("%s has no %q", l, id)
			}
		}
	}
}

type refusal string

func (r refusal) Error() string       { return "refused" }
func (r refusal) PasskeyCode() string { return string(r) }

func TestExplainErrorTranslatesEveryServerCode(t *testing.T) {
	cat := i18n.Default()
	defer func(old func(string, string) string) { Translate = old }(Translate)
	Translate = func(id, def string) string { return cat.Text("de", id, def) }
	for _, code := range client.ServerCodes {
		if code == client.CodeAccountExists {
			continue
		}
		info := ExplainError(refusal(code))
		Translate = func(_, def string) string { return def }
		english := ExplainError(refusal(code))
		Translate = func(id, def string) string { return cat.Text("de", id, def) }
		if info.Kind != ErrKindPasskey || info.Message == english.Message {
			t.Errorf("%s: %q kind %q", code, info.Message, info.Kind)
		}
	}
}
