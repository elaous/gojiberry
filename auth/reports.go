package auth

import (
	"context"
	"errors"
	"log"

	"github.com/elaous/otel-utils/report"
)

// log messages carry no tokens or user values
var reports = report.Registry{
	"AUT-001": "auth: sign-in: saving the login state failed",
	"AUT-002": "auth: sign-in: taking the login state failed",
	"AUT-003": "auth: sign-in: creating a session failed",
	"AUT-004": "auth: sign-out: deleting a session failed",
	"AUT-005": "auth: reading a session failed",
}

var safeWords = []string{"session", "state", "store"}

func logStoreFailure(ctx context.Context, r report.Error) {
	if !errors.Is(ctx.Err(), context.Canceled) {
		log.Print(r)
	}
}
