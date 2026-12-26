package passkey

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/elaous/gojiberry/auth"
)

type unreadSessions struct {
	auth.SessionStore
	fail *bool
}

func (s unreadSessions) GetSession(ctx context.Context, token string) (auth.User, bool, error) {
	if *s.fail {
		return auth.User{}, false, errLeak
	}
	return s.SessionStore.GetSession(ctx, token)
}

type countedCreates struct {
	*MemoryStore
	n int
}

func (s *countedCreates) Create(ctx context.Context, a *Account) error {
	s.n++
	return s.MemoryStore.Create(ctx, a)
}

type denyAll struct{}

func (denyAll) Allow(context.Context, string) (bool, time.Duration) { return false, time.Minute }

func TestAnUnreadSessionNeverRegistersAsSignedOut(t *testing.T) {
	log.SetOutput(&strings.Builder{})
	defer log.SetOutput(os.Stderr)
	store := &countedCreates{MemoryStore: NewMemoryStore()}
	r := newRig(t, store)
	unread := false
	r.mgr.SetSessionStore(unreadSessions{auth.NewMemorySessionStore(), &unread})
	session := r.register("ana@opendocs.io", "")
	body := asJSON(t, map[string]string{"email": "other@opendocs.io", "name": "Ana"})

	unread = true
	status, out := r.do("POST", "/auth/passkey/register/begin", session, body)
	if status != http.StatusInternalServerError || out["token"] != nil {
		t.Errorf("begin: %d %v", status, out)
	}

	for _, signedIn := range []string{session, "stale"} {
		begunBy := signedIn
		unread = false
		if begunBy == "stale" {
			begunBy = ""
		}
		_, begin := r.do("POST", "/auth/passkey/register/begin", begunBy, body)
		answer, err := r.user.Create(asJSON(t, map[string]any{"publicKey": begin["options"].(map[string]any)["publicKey"]}), origin)
		if err != nil {
			t.Fatal(err)
		}
		path := "/auth/passkey/register/finish?token=" + begin["token"].(string)
		made := store.n
		unread = true
		status, out = r.do("POST", path, signedIn, answer)
		if status != http.StatusInternalServerError || out["auth_token"] != nil || store.n != made {
			t.Errorf("finish: %d %v, %d accounts made", status, out, store.n-made)
		}
		unread = false
		if status, out = r.do("POST", path, begunBy, answer); status != http.StatusOK {
			t.Errorf("the challenge is kept for a retry: %d %v", status, out)
		}
	}
}

func TestATokenOverTheMissBudgetNeverRegistersAsSignedOut(t *testing.T) {
	store := &countedCreates{MemoryStore: NewMemoryStore()}
	r := newRig(t, store)
	session := r.register("ana@opendocs.io", "")
	body := []byte(`{"email":"ana@opendocs.io"}`)
	_, begin := r.do("POST", "/auth/passkey/register/begin", "", body)
	answer, err := r.user.Create(asJSON(t, map[string]any{"publicKey": begin["options"].(map[string]any)["publicKey"]}), origin)
	if err != nil {
		t.Fatal(err)
	}
	r.mgr.SetMissLimiter(denyAll{}, nil)
	r.do("GET", "/auth/me", "unknown", nil)
	made := store.n

	for _, path := range []string{"register/begin", "register/finish?token=" + begin["token"].(string)} {
		req := httptest.NewRequest("POST", "/auth/passkey/"+path, bytes.NewReader(answer))
		req.Header.Set("Authorization", "Bearer "+session)
		req.RemoteAddr = "127.0.0.1:1"
		res := httptest.NewRecorder()
		r.svc.Handler().ServeHTTP(res, req)
		if res.Code != http.StatusTooManyRequests || res.Header().Get("Retry-After") == "" || store.n != made {
			t.Errorf("%s: %d %v, %d accounts made", path, res.Code, res.Header(), store.n-made)
		}
	}
	if status, out := r.do("POST", "/auth/passkey/register/finish?token="+begin["token"].(string), "", answer); status != http.StatusOK {
		t.Errorf("a caller with no token can still sign up: %d %v", status, out)
	}
}
