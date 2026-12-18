// Package firmagob is a document.Signer backed by FirmaGob, the Chilean
// State's advanced electronic signature (FEA) platform operated by the
// Secretaría de Gobierno Digital. It talks plain HTTP to the "Integración API
// Firma v2" (manual of 2026-02-25), so it depends only on the standard
// library, go-jose (already in the module) and the document package.
//
// Only PDF signing is covered; XML, JSON and hash signing are out of scope.
// The request is POST {base}/firma/v2/files/tickets with a JSON body: a
// "token" (a JWT signed with HS256 and the application's secret, carrying
// run, entity, purpose and a short expiration in Chilean time), the
// "api_token_key" and a "files" array with the base64 PDF, its SHA-256 and an
// optional "layout". The signed PDF comes back base64 encoded in
// files[0].content.
//
// # Atendida and desatendida
//
// FirmaGob has two modes. In firma atendida the holder types a one-time
// password (OTP) from their device and the call carries it in the OTP header:
// set Request.OTP. In firma desatendida the OTP header is not sent: leave
// Request.OTP empty. Which mode applies to a holder is decided by the purpose
// registered with the RA, not by this package.
//
// # What FirmaGob does not do
//
// FirmaGob does not store signed documents and its answer carries no
// verification code or link. The consumer must keep the signed PDF (for
// example by storing the result of SignPDF through the document package) and
// add any verification code itself.
//
// # Retries
//
// Signing with an OTP consumes the OTP: a retry of an atendida call needs a
// fresh one. Errors wrapping ErrRejected will not succeed if sent again;
// ErrUnavailable errors may, subject to that caveat; an ErrInvalidResponse
// means FirmaGob answered 200 with a body that cannot be trusted, so whether
// the document was signed is unknown.
package firmagob

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	// FirmaGob expects "hora chilena". America/Santiago has daylight saving
	// time, so a fixed offset would be wrong half the year; embedding the
	// zone database (about 450 KB) keeps the token correct on minimal
	// containers (scratch, distroless) that ship no system tzdata.
	_ "time/tzdata"

	"github.com/go-jose/go-jose/v4"

	"github.com/kafeiih/vogel/document"
)

const (
	// ProductionURL is the production FirmaGob API.
	ProductionURL = "https://api.firma.digital.gob.cl"
	// TestURL is the FirmaGob test (cert) environment.
	TestURL = "https://api.firma.cert.digital.gob.cl"
)

const (
	ticketsRoute = "/firma/v2/files/tickets"
	// DefaultTimeout bounds one signing call when Config.Timeout is zero.
	DefaultTimeout = 30 * time.Second
	// DefaultMaxResponseBytes bounds the response read when
	// Config.MaxResponseBytes is zero.
	DefaultMaxResponseBytes int64 = 16 << 20
	// DefaultTokenTTL is the token lifetime when Config.TokenTTL is zero.
	DefaultTokenTTL = 5 * time.Minute
	// MaxTokenTTL is the longest lifetime FirmaGob accepts ("no puede ser
	// mayor a 30 minutos").
	MaxTokenTTL = 30 * time.Minute
	// MaxRequestBytes is FirmaGob's request limit ("5 MB"); the marshaled
	// JSON body is checked against it before sending. The manual does not
	// say whether MB means 10^6 or 2^20 bytes, so the smaller reading is
	// used: a body FirmaGob would refuse is never sent.
	MaxRequestBytes = 5_000_000

	errorTextLimit   = 512
	errorBodyLimit   = 64 << 10
	minSecretBytes   = 32
	maxOTPLength     = 32
	expirationLayout = "2006-01-02T15:04:05"
	redacted         = "[REDACTED]"
)

var (
	runPattern = regexp.MustCompile(`^[0-9]{1,9}$`)
	otpPattern = regexp.MustCompile(`^[0-9A-Za-z]{1,32}$`)
)

// Config configures a Client.
type Config struct {
	// BaseURL is the FirmaGob API: ProductionURL or TestURL. Required; it
	// must be an absolute http or https URL. A trailing slash is ignored.
	BaseURL string
	// APITokenKey is the application's api_token_key from its RA
	// registration ("sandbox" in the test environment). Required.
	APITokenKey string
	// Secret is the application's symmetric key, used to sign the JWT.
	// Required. It never leaves this process.
	Secret string
	// Entity is the institution's name exactly as it appears in the RA.
	// Required.
	Entity string
	// HTTPClient sends the requests. Nil uses a new *http.Client; inject one
	// to add tracing, proxies or TLS settings. The adapter uses a copy that
	// never follows redirects, whatever the injected CheckRedirect says.
	HTTPClient *http.Client
	// Timeout bounds one signing call, on top of any deadline already on the
	// caller's ctx. Zero uses DefaultTimeout.
	Timeout time.Duration
	// MaxResponseBytes bounds the response read into memory. Zero uses
	// DefaultMaxResponseBytes.
	MaxResponseBytes int64
	// TokenTTL is how long each JWT stays valid. Zero uses DefaultTokenTTL;
	// it must not exceed MaxTokenTTL.
	TokenTTL time.Duration
	// Now returns the current time; nil uses time.Now. Meant for tests.
	Now func() time.Time
}

// String redacts APITokenKey and Secret so that printing a Config (%v, %+v,
// %s) cannot leak them into logs.
func (c Config) String() string {
	return fmt.Sprintf("firmagob.Config{BaseURL:%q APITokenKey:%s Secret:%s Entity:%q Timeout:%s MaxResponseBytes:%d TokenTTL:%s}",
		c.BaseURL, redacted, redacted, c.Entity, c.Timeout, c.MaxResponseBytes, c.TokenTTL)
}

// GoString implements fmt.GoStringer with the same redaction as String.
func (c Config) GoString() string { return c.String() }

// Request is the per-document data FirmaGob needs besides the PDF.
type Request struct {
	// RUN is the signer's RUN as digits only: no dots, no dash and no check
	// digit ("12345678" for 12.345.678-5). Required.
	RUN string
	// Purpose is the purpose name exactly as registered in the RA. Required.
	Purpose string
	// OTP is the holder's one-time password for firma atendida. Empty means
	// firma desatendida and no OTP header is sent. Single use.
	OTP string
	// Description is the file description FirmaGob records. Required.
	Description string
	// Layout is the optional opaque layout string that embeds a visible
	// signature in the PDF (manual, Anexo B: an AgileSignerConfig XML with
	// the image, its coordinates and the page, or LAST). It is sent as given.
	Layout string
}

// String redacts the OTP so that printing a Request cannot leak it.
func (r Request) String() string {
	otp := ""
	if r.OTP != "" {
		otp = redacted
	}
	return fmt.Sprintf("firmagob.Request{RUN:%q Purpose:%q OTP:%q Description:%q}", r.RUN, r.Purpose, otp, r.Description)
}

// GoString implements fmt.GoStringer with the same redaction as String.
func (r Request) GoString() string { return r.String() }

// Client signs PDFs through FirmaGob. It is safe for concurrent use.
type Client struct {
	endpoint    string
	apiTokenKey string
	secret      []byte
	entity      string
	client      *http.Client
	timeout     time.Duration
	maxBytes    int64
	ttl         time.Duration
	now         func() time.Time
	zone        *time.Location
}

// String keeps the secret out of any printed Client.
func (c *Client) String() string { return "firmagob.Client{" + c.endpoint + "}" }

// GoString implements fmt.GoStringer.
func (c *Client) GoString() string { return c.String() }

// New validates cfg and returns a Client.
func New(cfg Config) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(cfg.BaseURL, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%w: base url %q must be an absolute http(s) url", ErrInvalidConfig, cfg.BaseURL)
	}
	// The request carries the JWT, api_token_key, the PDF and the OTP:
	// plain http is accepted only for a loopback host (a local test double).
	if u.Scheme == "http" && !isLoopback(u.Hostname()) {
		return nil, fmt.Errorf("%w: base url %q must use https", ErrInvalidConfig, cfg.BaseURL)
	}
	for _, f := range []struct{ name, v string }{
		{"APITokenKey", cfg.APITokenKey}, {"Secret", cfg.Secret}, {"Entity", cfg.Entity},
	} {
		if strings.TrimSpace(f.v) == "" {
			return nil, fmt.Errorf("%w: %s is required", ErrInvalidConfig, f.name)
		}
	}
	if len(cfg.Secret) < minSecretBytes {
		// go-jose refuses HS256 keys under 256 bits (RFC 7518 section 3.2);
		// failing here beats failing on the first signature.
		return nil, fmt.Errorf("%w: Secret must be at least %d bytes for HS256", ErrInvalidConfig, minSecretBytes)
	}
	ttl := cfg.TokenTTL
	if ttl == 0 {
		ttl = DefaultTokenTTL
	}
	if ttl < 0 || ttl > MaxTokenTTL {
		return nil, fmt.Errorf("%w: TokenTTL must be in (0, %s]", ErrInvalidConfig, MaxTokenTTL)
	}
	zone, err := time.LoadLocation("America/Santiago")
	if err != nil {
		return nil, fmt.Errorf("%w: load America/Santiago: %w", ErrInvalidConfig, err)
	}
	c := &Client{
		endpoint: u.String() + ticketsRoute, apiTokenKey: cfg.APITokenKey, secret: []byte(cfg.Secret),
		entity: cfg.Entity, client: cfg.HTTPClient, timeout: cfg.Timeout, maxBytes: cfg.MaxResponseBytes,
		ttl: ttl, now: cfg.Now, zone: zone,
	}
	// FirmaGob is called on one fixed endpoint, so a redirect is never
	// expected. Following one would replay the body (token, api_token_key,
	// PDF) and the OTP header, which net/http does not strip, to another
	// host. A copy of the caller's client is used so its own CheckRedirect
	// is overridden without mutating the caller's value; a 3xx then surfaces
	// as ErrUnexpectedStatus.
	base := cfg.HTTPClient
	if base == nil {
		base = &http.Client{}
	}
	noRedirect := *base
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	c.client = &noRedirect
	if c.timeout <= 0 {
		c.timeout = DefaultTimeout
	}
	if c.maxBytes <= 0 {
		c.maxBytes = DefaultMaxResponseBytes
	}
	if c.now == nil {
		c.now = time.Now
	}
	return c, nil
}

// Signer binds req to the Client and returns a document.Signer. The OTP in
// req is single use, so a Signer built for an atendida request is meant for
// one Sign call; for desatendida requests it can be reused. Validation of
// req happens at Sign time.
func (c *Client) Signer(req Request) document.Signer { return boundSigner{c: c, req: req} }

type boundSigner struct {
	c   *Client
	req Request
}

var _ document.Signer = boundSigner{}

func (s boundSigner) Sign(ctx context.Context, pdf []byte) ([]byte, error) {
	return s.c.SignPDF(ctx, pdf, s.req)
}

// String keeps the bound OTP out of any printed Signer.
func (s boundSigner) String() string { return "firmagob.Signer{" + s.req.String() + "}" }

// GoString implements fmt.GoStringer.
func (s boundSigner) GoString() string { return s.String() }

type fileItem struct {
	ContentType string `json:"content-type"`
	Content     string `json:"content"`
	Description string `json:"description"`
	Checksum    string `json:"checksum"`
	Layout      string `json:"layout,omitempty"`
}

type ticketRequest struct {
	Token       string     `json:"token"`
	APITokenKey string     `json:"api_token_key"`
	Files       []fileItem `json:"files"`
}

// SignPDF signs pdf with the holder identified by req and returns the signed
// PDF. See the package documentation for retry semantics and the error
// sentinels.
func (c *Client) SignPDF(ctx context.Context, pdf []byte, req Request) ([]byte, error) {
	if err := validate(pdf, req); err != nil {
		return nil, err
	}
	token, err := c.token(req)
	if err != nil {
		return nil, fmt.Errorf("firmagob: build token: %w", err)
	}
	sum := sha256.Sum256(pdf)
	checksum := hex.EncodeToString(sum[:])
	payload, err := json.Marshal(ticketRequest{
		Token: token, APITokenKey: c.apiTokenKey,
		Files: []fileItem{{
			ContentType: document.ContentType, Content: base64.StdEncoding.EncodeToString(pdf),
			Description: req.Description, Checksum: checksum, Layout: req.Layout,
		}},
	})
	if err != nil {
		return nil, fmt.Errorf("firmagob: build request: %w", err)
	}
	if len(payload) > MaxRequestBytes {
		return nil, fmt.Errorf("%w: %d bytes, FirmaGob accepts at most %d", ErrRequestTooLarge, len(payload), MaxRequestBytes)
	}

	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("firmagob: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if req.OTP != "" {
		httpReq.Header.Set("OTP", req.OTP)
	}

	// The token's payload and signature segments are listed on their own
	// too, so a partial echo of the JWT is still redacted.
	sc := scrubber{secrets: append([]string{token, string(c.secret), c.apiTokenKey, req.OTP}, strings.Split(token, ".")[1:]...)}
	resp, err := c.client.Do(httpReq)
	if err != nil {
		// err stays in the chain so context.Canceled and DeadlineExceeded
		// remain matchable; its text is scrubbed defensively.
		return nil, &classified{msg: "firmagob: sign request: " + sc.scrub(err.Error()), errs: []error{ErrUnavailable, err}}
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, statusError(resp, sc)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBytes+1))
	if err != nil {
		// FirmaGob already answered 200, so it has probably signed and spent
		// the OTP: the outcome is unknown, never transient.
		return nil, &classified{msg: "firmagob: read response: " + sc.scrub(err.Error()), errs: []error{ErrInvalidResponse, err}}
	}
	if int64(len(body)) > c.maxBytes {
		// As with a failed read, FirmaGob already answered 200: the document
		// may be signed and the OTP spent, so the outcome is unknown.
		return nil, &classified{
			msg:  fmt.Sprintf("firmagob: response exceeds the configured size limit (%d bytes)", c.maxBytes),
			errs: []error{ErrResponseTooLarge, ErrInvalidResponse},
		}
	}
	return parseSigned(body, checksum, sc)
}

func validate(pdf []byte, req Request) error {
	switch {
	case len(pdf) == 0:
		return fmt.Errorf("%w: pdf is empty", ErrInvalidInput)
	case !runPattern.MatchString(req.RUN):
		return fmt.Errorf("%w: RUN must be 1 to 9 digits, without dots, dash or check digit", ErrInvalidInput)
	case strings.TrimSpace(req.Purpose) == "":
		return fmt.Errorf("%w: Purpose is required", ErrInvalidInput)
	case strings.TrimSpace(req.Description) == "":
		return fmt.Errorf("%w: Description is required", ErrInvalidInput)
	case req.OTP != "" && !otpPattern.MatchString(req.OTP):
		// The value is deliberately not echoed.
		return fmt.Errorf("%w: OTP must be 1 to %d letters or digits", ErrInvalidInput, maxOTPLength)
	}
	return nil
}

type claims struct {
	RUN        string `json:"run"`
	Entity     string `json:"entity"`
	Purpose    string `json:"purpose"`
	Expiration string `json:"expiration"`
}

func (c *Client) token(req Request) (string, error) {
	payload, err := json.Marshal(claims{
		RUN: req.RUN, Entity: c.entity, Purpose: req.Purpose,
		Expiration: c.now().In(c.zone).Add(c.ttl).Format(expirationLayout),
	})
	if err != nil {
		return "", err
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.HS256, Key: c.secret},
		(&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		return "", err
	}
	jws, err := signer.Sign(payload)
	if err != nil {
		return "", err
	}
	return jws.CompactSerialize()
}

type signedResponse struct {
	Files []struct {
		Content          string `json:"content"`
		Status           string `json:"status"`
		ChecksumOriginal string `json:"checksum_original"`
	} `json:"files"`
	Metadata struct {
		OTPExpired  bool `json:"otpExpired"`
		OTPExpired2 bool `json:"OTP_expired"`
	} `json:"metadata"`
}

func parseSigned(body []byte, sentChecksum string, sc scrubber) ([]byte, error) {
	var r signedResponse
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("%w: body is not the expected JSON", ErrInvalidResponse)
	}
	if r.Metadata.OTPExpired || r.Metadata.OTPExpired2 {
		return nil, &classified{msg: "firmagob: the OTP expired", errs: []error{ErrOTPInvalid, ErrRejected}}
	}
	if len(r.Files) == 0 {
		return nil, fmt.Errorf("%w: no files in the response", ErrInvalidResponse)
	}
	f := r.Files[0]
	if f.Status != "OK" {
		return nil, &classified{msg: "firmagob: file not signed, status " + sc.bound(f.Status), errs: []error{ErrRejected}}
	}
	if !strings.EqualFold(f.ChecksumOriginal, sentChecksum) {
		return nil, fmt.Errorf("%w: checksum_original does not match the document sent", ErrInvalidResponse)
	}
	if f.Content == "" {
		return nil, fmt.Errorf("%w: signed content is empty", ErrInvalidResponse)
	}
	out, err := base64.StdEncoding.DecodeString(f.Content)
	if err != nil || len(out) == 0 {
		return nil, fmt.Errorf("%w: signed content is not valid base64", ErrInvalidResponse)
	}
	return out, nil
}

// isLoopback reports whether host is localhost or a loopback IP.
func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
