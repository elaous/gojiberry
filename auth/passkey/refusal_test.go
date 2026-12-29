package passkey

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/elaous/gojiberry/auth"
	"github.com/elaous/gojiberry/auth/passkey/client"
)

func TestEveryRefusalHasACodeTheClientKnows(t *testing.T) {
	for want, err := range map[string]error{
		client.CodeAccountExists:    ErrAlreadyCreated,
		client.CodeNeedEmail:        ErrNeedEmail,
		client.CodeExpiredChallenge: ErrBadChallenge,
		client.CodeLastPasskey:      ErrLastPasskey,
		client.CodeSessionMismatch:  ErrSessionMismatch,
		client.CodeRateLimited:      &auth.MissLimitError{},
		client.CodeBusy:             ErrBusy,
		client.CodeStoreFull:        auth.ErrStoreFull,
		client.CodeNotFound:         ErrNotFound,
		client.CodeInternal:         errStore,
		client.CodeFailed:           errors.New("anything else"),
	} {
		rec := httptest.NewRecorder()
		fail(rec, err)
		var out map[string]string
		if e := json.Unmarshal(rec.Body.Bytes(), &out); e != nil || out["code"] != want || !slices.Contains(client.ServerCodes, out["code"]) {
			t.Errorf("%v: code %q, want %q", err, out["code"], want)
		}
	}
}
