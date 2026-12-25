package auth

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

var errLeak = errors.New("open /srv/data/__sessions__/1/9f86d081: session c2VjcmV0 ana@opendocs.io")

type failingStore struct{ SessionStore }

func (failingStore) PutSession(context.Context, User, time.Duration) (string, error) {
	return "", errLeak
}

func (failingStore) GetSession(context.Context, string) (User, bool, error) {
	return User{}, false, errLeak
}

func (failingStore) DeleteSession(context.Context, string) error { return errLeak }

func (failingStore) PutState(context.Context, LoginState, time.Duration) (string, error) {
	return "", errLeak
}

func (failingStore) TakeState(context.Context, string) (LoginState, bool, error) {
	return LoginState{}, false, errLeak
}

type failingPut struct{ SessionStore }

func (failingPut) PutSession(context.Context, User, time.Duration) (string, error) {
	return "", errLeak
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &logs
}

func checkCoded(t *testing.T, code, line, answer string) {
	t.Helper()
	if !strings.Contains(line, code+" ") || !strings.Contains(line, "auth/http.go:") {
		t.Errorf("%s: logged %q", code, line)
	}
	for _, private := range []string{"/srv", "9f86d081", "c2VjcmV0", "ana@"} {
		if strings.Contains(line, private) || strings.Contains(answer, private) {
			t.Errorf("%s: %q reached the log %q or the answer %q", code, private, line, answer)
		}
	}
}

func TestSessionStoreFailuresAreCodedAndCarryNoUserValues(t *testing.T) {
	f := newFakeOIDCProvider(t)
	m := newTestManager(t, f.srv.URL)
	m.SetSessionStore(failingStore{})
	routes := m.Routes()
	logs := captureLog(t)

	for _, c := range []struct {
		code, method, path string
		status             int
	}{
		{"AUT-001", http.MethodGet, "/auth/test/login", http.StatusInternalServerError},
		{"AUT-002", http.MethodGet, "/auth/test/callback?state=x&code=y", http.StatusServiceUnavailable},
		{"AUT-004", http.MethodPost, "/auth/logout", http.StatusServiceUnavailable},
		{"AUT-005", http.MethodGet, "/auth/me", http.StatusUnauthorized},
	} {
		logs.Reset()
		req := httptest.NewRequest(c.method, c.path, nil)
		req.Header.Set("Authorization", "Bearer token")
		w := httptest.NewRecorder()
		routes.ServeHTTP(w, req)
		if w.Code != c.status {
			t.Errorf("%s: status %d, want %d", c.code, w.Code, c.status)
		}
		checkCoded(t, c.code, logs.String(), w.Body.String())
	}
}

func TestAFailedSessionSaveIsCodedAndNotAnswered(t *testing.T) {
	f := newFakeOIDCProvider(t)
	m := newTestManager(t, f.srv.URL)
	m.SetSessionStore(failingPut{NewMemorySessionStore()})
	routes := m.Routes()
	logs := captureLog(t)

	w := httptest.NewRecorder()
	routes.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/auth/test/login", nil))
	loc, err := url.Parse(w.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	f.nonce = loc.Query().Get("nonce")

	w = httptest.NewRecorder()
	routes.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/auth/test/callback?code=c&state="+url.QueryEscape(loc.Query().Get("state")), nil))
	if w.Code != http.StatusInternalServerError {
		t.Errorf("status %d: %s", w.Code, w.Body)
	}
	checkCoded(t, "AUT-003", logs.String(), w.Body.String())
}

func TestAnExpiredRequestStillLogsTheStoreFailure(t *testing.T) {
	f := newFakeOIDCProvider(t)
	m := newTestManager(t, f.srv.URL)
	m.SetSessionStore(failingStore{})
	logs := captureLog(t)

	ctx, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/auth/me", nil).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer token")
	m.CurrentUser(req)
	if !strings.Contains(logs.String(), "AUT-005 ") {
		t.Errorf("logged %q", logs)
	}
}

func TestACanceledRequestLogsNoStoreFailure(t *testing.T) {
	f := newFakeOIDCProvider(t)
	m := newTestManager(t, f.srv.URL)
	m.SetSessionStore(failingStore{})
	logs := captureLog(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodGet, "/auth/me", nil).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer token")
	if _, ok := m.CurrentUser(req); ok {
		t.Error("signed in from a failing store")
	}
	if logs.Len() != 0 {
		t.Errorf("logged %q", logs)
	}
}
