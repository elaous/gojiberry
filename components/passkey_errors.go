package components

import (
	"errors"

	"github.com/elaous/gojiberry/auth/passkey/client"
)

func init() {
	RegisterErrorGroups(
		// ErrTimedOut and ErrNotVerified are ErrCancelled: they come first
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.timedOut", Default: "The passkey prompt was open for a minute and nobody answered it. Try again and answer the prompt on your device.",
			Match: func(err error) bool { return errors.Is(err, client.ErrTimedOut) }},
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.notVerified", Default: "Your device could not verify that it is you: the PIN or fingerprint did not match, or no screen lock is set up on this device. Set one up, or try again.",
			Match: func(err error) bool { return errors.Is(err, client.ErrNotVerified) }},
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.cancelled", Default: "The passkey prompt was closed or refused, so nothing was done. Try again when you are ready.",
			Match: func(err error) bool { return errors.Is(err, client.ErrCancelled) }},
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.already", Default: "This device already has a passkey for this account. Use another device or another security key.",
			Match: func(err error) bool { return errors.Is(err, client.ErrAlreadyRegistered) }},
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.insecure", Default: "Passkeys only work on a secure page (https, or localhost) and for the website's own address. Open the page from its https address.",
			Match: func(err error) bool { return errors.Is(err, client.ErrInsecureContext) }},
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.unsupported", Default: "This device or security key cannot do what the page asked (a passkey that can be found by the site and checks that it is you). Use another device or another security key.",
			Match: func(err error) bool { return errors.Is(err, client.ErrUnsupportedAuthenticator) }},
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.needEmail", Default: "An e-mail address is needed to make an account.",
			Match: func(err error) bool { return client.Code(err) == client.CodeNeedEmail }},
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.expired", Default: "The sign-in expired or was already used. Start again.",
			Match: func(err error) bool { return client.Code(err) == client.CodeExpiredChallenge }},
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.lastPasskey", Default: "This is the only way to sign in to the account. Add another passkey or sign-in method first.",
			Match: func(err error) bool { return client.Code(err) == client.CodeLastPasskey }},
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.otherSession", Default: "This registration was started by another session. Start again.",
			Match: func(err error) bool { return client.Code(err) == client.CodeSessionMismatch }},
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.rateLimited", Default: "Too many requests. Wait a moment and try again.",
			Match: func(err error) bool { return client.Code(err) == client.CodeRateLimited }},
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.busy", Default: "Too many sign-ins are in progress. Try again shortly.",
			Match: func(err error) bool { return client.Code(err) == client.CodeBusy }},
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.storeFull", Default: "The server cannot take more sign-ins right now. Try again later.",
			Match: func(err error) bool { return client.Code(err) == client.CodeStoreFull }},
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.notFound", Default: "That passkey was not found.",
			Match: func(err error) bool { return client.Code(err) == client.CodeNotFound }},
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.internal", Default: "The server had a problem. Try again shortly.",
			Match: func(err error) bool { return client.Code(err) == client.CodeInternal }},
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.signInFailed", Default: "Passkey sign-in failed. Try again, or use another passkey.",
			Match: func(err error) bool { return client.Code(err) == client.CodeSignInFailed }},
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.signedOut", Default: "You are not signed in. Sign in and try again.",
			Match: func(err error) bool { return client.Code(err) == client.CodeSignedOut }},
		ErrorGroup{Kind: ErrKindPasskey, ID: "err.passkey.failed", Default: "The server did not accept the passkey request. Try again.",
			Match: func(err error) bool { return client.Code(err) == client.CodeFailed }},
	)
}
