package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type denyMisses struct{}

func (denyMisses) Allow(context.Context, string) (bool, time.Duration) { return false, time.Minute }

func TestReadSessionTellsUnreadFromSignedOut(t *testing.T) {
	logs := captureLog(t)
	m, err := NewManager(context.Background(), Config{BaseURL: "https://opendocs.io"})
	if err != nil {
		t.Fatal(err)
	}
	read := func(token string) error {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		_, ok, err := m.ReadSession(r)
		if ok {
			t.Errorf("%q: signed in", token)
		}
		return err
	}
	if err := read("unknown"); err != nil {
		t.Errorf("unknown token: %v", err)
	}
	m.SetMissLimiter(denyMisses{}, nil)
	_ = read("unknown")
	var blocked *MissLimitError
	if err := read("unknown"); !errors.As(err, &blocked) || blocked.Wait <= 0 {
		t.Errorf("over the budget: %v", err)
	}
	m.SetMissLimiter(nil, nil)
	m.SetSessionStore(failingStore{})
	if err := read(""); err != nil {
		t.Errorf("no token: %v", err)
	}
	if err := read("unknown"); err != ErrSessionUnread {
		t.Errorf("failing store: %v", err)
	}
	checkCoded(t, "AUT-005", logs.String(), ErrSessionUnread.Error())
}
