package oidc

import "time"

// SetRefreshClock replaces the clock that throttles JWKS refetches, so tests
// can move time without sleeping.
func SetRefreshClock(a *Authenticator, now func() time.Time) { a.gate.now = now }
