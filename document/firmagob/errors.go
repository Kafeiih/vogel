package firmagob

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Sentinel errors callers can branch on via errors.Is. The secret, the JWT
// and the OTP never appear in any error text.
var (
	// ErrInvalidConfig reports a Config New refuses.
	ErrInvalidConfig = errors.New("firmagob: invalid config")
	// ErrInvalidInput reports a Request or PDF refused before sending (RUN
	// with dots or dash, missing purpose, malformed OTP...).
	ErrInvalidInput = errors.New("firmagob: invalid input")
	// ErrRequestTooLarge reports a request over FirmaGob's 5 MB limit. It is
	// refused without calling the server when the body exceeds
	// MaxRequestBytes, and also matches a 413 answer from FirmaGob, which
	// then wraps ErrRejected too. A smaller PDF is needed.
	ErrRequestTooLarge = errors.New("firmagob: request exceeds FirmaGob's 5 MB limit")
	// ErrRejected is wrapped by every error where FirmaGob refused the
	// request and sending it again unchanged cannot help (400, 404, an OTP
	// problem, a file that failed to sign).
	ErrRejected = errors.New("firmagob: request rejected")
	// ErrOTPInvalid reports a wrong, missing or expired OTP (412, a body
	// status 401, a 400 whose message names the OTP, or metadata otpExpired).
	// The holder needs a new OTP. It also wraps ErrRejected.
	ErrOTPInvalid = errors.New("firmagob: OTP invalid or expired")
	// ErrOTPLocked reports 429: too many wrong OTPs (5), requests stay
	// blocked until a correct OTP is entered. It also wraps ErrRejected.
	ErrOTPLocked = errors.New("firmagob: too many OTP attempts")
	// ErrUnavailable reports a transient failure: 500, 502, 503, 504, a
	// transport error or a timeout. A retry may succeed (with a fresh OTP).
	// It does not prove nothing was signed: a timeout or a gateway 504 after
	// the request was sent may follow a signature FirmaGob already made, so
	// a retry in firma atendida can cost the holder another OTP.
	ErrUnavailable = errors.New("firmagob: service unavailable")
	// ErrUnexpectedStatus reports any other HTTP status. It is not
	// classified as permanent or transient.
	ErrUnexpectedStatus = errors.New("firmagob: unexpected response status")
	// ErrInvalidResponse reports a 200 whose body is malformed, lacks the
	// signed content or does not match the document sent. It deliberately
	// wraps neither ErrRejected nor ErrUnavailable: the document may have
	// been signed, so the caller decides (and an OTP is already spent).
	ErrInvalidResponse = errors.New("firmagob: invalid response")
	// ErrResponseTooLarge reports a response over Config.MaxResponseBytes;
	// the body is discarded. It always comes with ErrInvalidResponse, since
	// FirmaGob answered 200 and may already have signed.
	ErrResponseTooLarge = errors.New("firmagob: response exceeds the configured size limit")
)

// classified carries a message and the sentinels (and causes) it matches.
type classified struct {
	msg  string
	errs []error
}

func (e *classified) Error() string   { return e.msg }
func (e *classified) Unwrap() []error { return e.errs }

// scrubber removes secrets from text taken from FirmaGob or the transport.
type scrubber struct{ secrets []string }

func (s scrubber) scrub(text string) string {
	for _, v := range s.secrets {
		if v != "" {
			text = strings.ReplaceAll(text, v, redacted)
		}
	}
	return text
}

// bound scrubs text and keeps it to errorTextLimit bytes on a rune boundary.
func (s scrubber) bound(text string) string {
	text = strings.ToValidUTF8(strings.TrimSpace(s.scrub(text)), "?")
	if len(text) <= errorTextLimit {
		return text
	}
	cut := errorTextLimit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "..."
}

// statusError maps a non-200 response to its sentinels.
func statusError(resp *http.Response, sc scrubber) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, errorBodyLimit))
	var body struct {
		Status int    `json:"status"`
		Error  string `json:"error"`
	}
	text := strings.TrimSpace(string(raw))
	if json.Unmarshal(raw, &body) == nil && body.Error != "" {
		text = body.Error
	}
	text = sc.bound(text)

	var errs []error
	switch {
	case resp.StatusCode == http.StatusRequestEntityTooLarge:
		errs = []error{ErrRequestTooLarge, ErrRejected}
	case resp.StatusCode == http.StatusTooManyRequests:
		errs = []error{ErrOTPLocked, ErrRejected}
	case resp.StatusCode == http.StatusInternalServerError, resp.StatusCode == http.StatusBadGateway,
		resp.StatusCode == http.StatusServiceUnavailable, resp.StatusCode == http.StatusGatewayTimeout:
		// Checked before the body status: a gateway relaying an upstream
		// body must not turn a transient failure into an OTP rejection.
		errs = []error{ErrUnavailable}
	case resp.StatusCode == http.StatusPreconditionFailed || body.Status == http.StatusUnauthorized:
		errs = []error{ErrOTPInvalid, ErrRejected}
	case resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusNotFound:
		errs = []error{ErrRejected}
		if strings.Contains(strings.ToLower(text), "otp") {
			errs = []error{ErrOTPInvalid, ErrRejected}
		}
	default:
		errs = []error{ErrUnexpectedStatus}
	}
	return &classified{msg: "firmagob: HTTP " + strconv.Itoa(resp.StatusCode) + ": " + text, errs: errs}
}
