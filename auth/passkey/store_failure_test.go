package passkey

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/elaous/gojiberry/auth"
	"github.com/elaous/gojiberry/docstore"
)

const leak = "open /srv/data/cGFzc2tleTpzZWNyZXQ: passkey:c2VjcmV0 ana@opendocs.io"

var errLeak = errors.New(leak)

type failingStore struct {
	*MemoryStore
	fail string
}

func (s *failingStore) Get(ctx context.Context, id string) (*Account, error) {
	if s.fail == "Get" {
		return nil, errLeak
	}
	return s.MemoryStore.Get(ctx, id)
}

func (s *failingStore) ByHandle(ctx context.Context, h []byte) (*Account, error) {
	if s.fail == "ByHandle" {
		return nil, errLeak
	}
	return s.MemoryStore.ByHandle(ctx, h)
}

func (s *failingStore) Create(ctx context.Context, a *Account) error {
	if s.fail == "Create" {
		return errLeak
	}
	return s.MemoryStore.Create(ctx, a)
}

func (s *failingStore) Update(ctx context.Context, id string, fn func(*Account) error) error {
	switch s.fail {
	case "Update":
		return errLeak
	case "Exists":
		return fmt.Errorf("%s: %w", leak, ErrExists)
	case "Missing":
		return fmt.Errorf("%s: %w", leak, ErrNotFound)
	}
	return s.MemoryStore.Update(ctx, id, fn)
}

type failingSessions struct {
	auth.SessionStore
	fail *bool
}

func (s failingSessions) PutSession(ctx context.Context, u auth.User, ttl time.Duration) (string, error) {
	if *s.fail {
		return "", errLeak
	}
	return s.SessionStore.PutSession(ctx, u, ttl)
}

func TestStoreFailuresAreCodedAndCarryNoUserValues(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	store := &failingStore{MemoryStore: NewMemoryStore()}
	r := newRig(t, store)
	sessionsFail := false
	r.mgr.SetSessionStore(failingSessions{auth.NewMemorySessionStore(), &sessionsFail})
	session := r.register("ana@opendocs.io", "")
	_, list := r.do("GET", "/auth/passkey/credentials", session, nil)
	cred := list["list"].([]any)[0].(map[string]any)["id"].(string)

	check := func(name, code string, status, want int, out map[string]any) {
		t.Helper()
		line, answer := logs.String(), fmt.Sprint(out)
		logs.Reset()
		if status != want {
			t.Errorf("%s: status %d, want %d: %v", name, status, want, out)
		}
		if !strings.Contains(line, code) || !strings.Contains(line, "passkey/service.go:") {
			t.Errorf("%s: logged %q, want %s", name, line, code)
		}
		for _, private := range []string{"/srv", "cGFz", "c2VjcmV0", "ana@"} {
			if strings.Contains(line, private) || strings.Contains(answer, private) {
				t.Errorf("%s: %q reached the log %q or the answer %q", name, private, line, answer)
			}
		}
	}
	body := []byte(`{"email":"ana@opendocs.io"}`)

	store.fail = "Get"
	status, out := r.do("GET", "/auth/passkey/credentials", session, nil)
	check("list", "PKY-010", status, 500, out)
	status, out = r.do("POST", "/auth/passkey/register/begin", session, body)
	check("begin", "PKY-004", status, 500, out)

	store.fail = ""
	_, begin := r.do("POST", "/auth/passkey/register/begin", session, body)
	answer, err := r.user.Create(asJSON(t, map[string]any{"publicKey": begin["options"].(map[string]any)["publicKey"]}), origin)
	if err != nil {
		t.Fatal(err)
	}
	store.fail = "Get"
	status, out = r.do("POST", "/auth/passkey/register/finish?token="+begin["token"].(string), session, answer)
	check("finish read", "PKY-005", status, 500, out)

	for _, c := range []struct{ fail, code string }{{"Create", "PKY-006"}, {"Update", "PKY-007"}} {
		store.fail = ""
		signedIn := ""
		if c.fail == "Update" {
			signedIn = session
		}
		_, begin = r.do("POST", "/auth/passkey/register/begin", signedIn, body)
		answer, err = r.user.Create(asJSON(t, map[string]any{"publicKey": begin["options"].(map[string]any)["publicKey"]}), origin)
		if err != nil {
			t.Fatal(err)
		}
		store.fail = c.fail
		status, out = r.do("POST", "/auth/passkey/register/finish?token="+begin["token"].(string), signedIn, answer)
		check(c.fail, c.code, status, 500, out)
	}

	store.fail = ""
	status, out = r.do("DELETE", "/auth/passkey/credentials/"+cred, "", nil)
	if status != http.StatusUnauthorized {
		t.Fatal(status, out)
	}
	store.fail = "Update"
	status, out = r.do("DELETE", "/auth/passkey/credentials/"+cred, session, nil)
	check("remove", "PKY-011", status, 500, out)
	store.fail = "Exists"
	status, out = r.do("DELETE", "/auth/passkey/credentials/"+cred, session, nil)
	check("remove, wrapped exists", "PKY-011", status, 500, out)
	store.fail = "Missing"
	status, out = r.do("DELETE", "/auth/passkey/credentials/"+cred, session, nil)
	if status != http.StatusNotFound || out["error"] != ErrNotFound.Error() {
		t.Errorf("a wrapped not found: %d %v", status, out)
	}
	logs.Reset()
}

func TestSignInStoreFailuresAreLogged(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	store := &failingStore{MemoryStore: NewMemoryStore()}
	r := newRig(t, store)
	sessionsFail := false
	r.mgr.SetSessionStore(failingSessions{auth.NewMemorySessionStore(), &sessionsFail})
	r.register("ana@opendocs.io", "")
	for _, c := range []struct {
		fail, code string
		sessions   bool
		status     int
	}{
		{"ByHandle", "PKY-008", false, http.StatusUnauthorized},
		{"Update", "PKY-009", false, http.StatusUnauthorized},
		{"", "PKY-012", true, http.StatusInternalServerError},
	} {
		store.fail, sessionsFail = c.fail, c.sessions
		logs.Reset()
		status, out := r.login()
		line, answer := logs.String(), fmt.Sprint(out)
		if status != c.status || !strings.Contains(line, c.code) {
			t.Errorf("%s: %d %v, logged %q", c.code, status, out, line)
		}
		if strings.Contains(line+answer, "/srv") || strings.Contains(line+answer, "c2VjcmV0") || strings.Contains(line+answer, "ana@") {
			t.Errorf("%s leaks: %q %q", c.code, line, answer)
		}
	}
}

type failingTake struct{ ChallengeStore }

func (failingTake) Take(context.Context, string) (Challenge, bool, error) {
	return Challenge{}, false, errLeak
}

func TestAChallengeStoreThatCannotTakeIsLogged(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	r := newRigWith(t, NewMemoryStore(), Config{Challenges: failingTake{NewMemoryChallenges(0)}})
	status, out := r.do("POST", "/auth/passkey/login/finish?token=x", "", []byte(`{}`))
	line := logs.String()
	if status != http.StatusGone || !strings.Contains(line, "PKY-003") {
		t.Errorf("%d %v, logged %q", status, out, line)
	}
	if strings.Contains(line, "/srv") || strings.Contains(line, "ana@") {
		t.Errorf("leaks: %q", line)
	}
}

func TestAFailedReadNeverOverwritesAnAccount(t *testing.T) {
	ctx := context.Background()
	inner := &failingStore{MemoryStore: NewMemoryStore()}
	if err := inner.Put(ctx, &Account{ID: "google:1", Handle: []byte("h"), Name: "kept"}); err != nil {
		t.Fatal(err)
	}
	r := newRig(t, plainStore{inner})
	inner.fail = "Get"
	if err := r.svc.create(ctx, &Account{ID: "google:1", Handle: []byte("h2")}); !errors.Is(err, errLeak) {
		t.Fatalf("create with a failing read: %v", err)
	}
	inner.fail = ""
	a, err := inner.Get(ctx, "google:1")
	if err != nil || a.Name != "kept" {
		t.Fatalf("overwritten: %+v %v", a, err)
	}
}

type failingLoad struct{ docstore.Adapter }

func (failingLoad) Load(context.Context, string) (docstore.Document, error) {
	return docstore.Document{}, errLeak
}

func TestAdapterStoreCreateStopsOnAFailedRead(t *testing.T) {
	mem := docstore.NewMemoryAdapter()
	s := &AdapterStore{Adapter: failingLoad{mem}}
	if err := s.Create(context.Background(), &Account{ID: "google:1", Handle: []byte("h")}); !errors.Is(err, errLeak) {
		t.Fatalf("%v", err)
	}
}

type leakyChallengeList struct{ *docstore.MemoryAdapter }

func (leakyChallengeList) ListPrefix(context.Context, string) ([]docstore.Meta, error) {
	return nil, errLeak
}

func TestChallengeSweepFailuresAreCodedAndCarryNoUserValues(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	s, err := NewStoreChallenges(leakyChallengeList{docstore.NewMemoryAdapter()}, 0)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s.StartChallengeSweep(ctx, time.Hour)
	line := logs.String()
	if strings.Count(line, "PKY-014 ") != startSweepAttempts-1 || strings.Count(line, "PKY-015 ") != 1 {
		t.Errorf("logged %q", line)
	}
	for _, private := range []string{"/srv", "cGFz", "c2VjcmV0", "ana@"} {
		if strings.Contains(line, private) {
			t.Errorf("%q reached the log %q", private, line)
		}
	}
}
