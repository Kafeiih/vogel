package firmagob_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kafeiih/vogel/document"
	"github.com/kafeiih/vogel/document/firmagob"
)

const (
	testSecret = "s3cr3t-app-secret-0123456789-abcdef"
	testKey    = "api-token-key-xyz"
	testEntity = "Subsecretaría de Prueba"
	testOTP    = "493817"
)

// fixed instants: one in Chilean summer time (UTC-3), one in winter (UTC-4).
var (
	summer = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	winter = time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
)

type captured struct {
	method, path, contentType string
	otp                       []string
	body                      map[string]any
	raw                       []byte
}

func sha(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func okBody(sent, signed []byte) string {
	return fmt.Sprintf(`{"files":[{"content":%q,"status":"OK","contentType":"application/pdf","description":"d","checksum_original":%q,"checksum_signed":"x"}],"metadata":{"otpExpired":false,"filesSigned":1,"signedFailed":0,"objectsReceived":1}}`,
		base64.StdEncoding.EncodeToString(signed), sha(sent))
}

func newClient(t *testing.T, h http.Handler, mut func(*firmagob.Config)) (*firmagob.Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	cfg := firmagob.Config{
		BaseURL: srv.URL + "/", APITokenKey: testKey, Secret: testSecret, Entity: testEntity,
		HTTPClient: srv.Client(), Now: func() time.Time { return summer },
	}
	if mut != nil {
		mut(&cfg)
	}
	c, err := firmagob.New(cfg)
	require.NoError(t, err)
	return c, srv
}

func capture(t *testing.T, cap *captured, status int, resp func(pdfSent []byte) string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cap.method, cap.path, cap.contentType = r.Method, r.URL.Path, r.Header.Get("Content-Type")
		cap.otp = r.Header.Values("OTP")
		raw, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		cap.raw = raw
		cap.body = map[string]any{}
		require.NoError(t, json.Unmarshal(raw, &cap.body))
		var sent []byte
		if files, ok := cap.body["files"].([]any); ok && len(files) == 1 {
			c, _ := files[0].(map[string]any)["content"].(string)
			sent, _ = base64.StdEncoding.DecodeString(c)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, resp(sent))
	})
}

func validReq() firmagob.Request {
	return firmagob.Request{RUN: "12345678", Purpose: "Propósito Firma", Description: "Certificado", OTP: testOTP}
}

func TestSignPDF_RequestShapeAtendida(t *testing.T) {
	pdf := []byte("%PDF-1.7 original")
	signed := []byte("%PDF-1.7 signed")
	var cap captured
	c, _ := newClient(t, capture(t, &cap, 200, func(sent []byte) string { return okBody(sent, signed) }), nil)

	out, err := c.SignPDF(context.Background(), pdf, validReq())
	require.NoError(t, err)
	assert.Equal(t, signed, out)

	assert.Equal(t, http.MethodPost, cap.method)
	assert.Equal(t, "/firma/v2/files/tickets", cap.path)
	assert.Contains(t, cap.contentType, "application/json")
	assert.Equal(t, []string{testOTP}, cap.otp)
	assert.Equal(t, testKey, cap.body["api_token_key"])
	assert.NotEmpty(t, cap.body["token"])
	files := cap.body["files"].([]any)
	require.Len(t, files, 1)
	f := files[0].(map[string]any)
	assert.Equal(t, "application/pdf", f["content-type"])
	assert.Equal(t, base64.StdEncoding.EncodeToString(pdf), f["content"])
	assert.Equal(t, "Certificado", f["description"])
	assert.Equal(t, sha(pdf), f["checksum"])
	assert.NotContains(t, f, "layout")
}

func TestSignPDF_DesatendidaOmitsOTPHeader_LayoutOnlyWhenSet(t *testing.T) {
	var cap captured
	c, _ := newClient(t, capture(t, &cap, 200, func(sent []byte) string { return okBody(sent, []byte("s")) }), nil)

	req := validReq()
	req.OTP = ""
	req.Layout = "<AgileSignerConfig/>"
	_, err := c.SignPDF(context.Background(), []byte("pdf"), req)
	require.NoError(t, err)
	assert.Empty(t, cap.otp, "no OTP header for firma desatendida")
	f := cap.body["files"].([]any)[0].(map[string]any)
	assert.Equal(t, "<AgileSignerConfig/>", f["layout"])
}

func parseToken(t *testing.T, tok string) map[string]string {
	t.Helper()
	jws, err := jose.ParseSignedCompact(tok, []jose.SignatureAlgorithm{jose.HS256})
	require.NoError(t, err)
	payload, err := jws.Verify([]byte(testSecret))
	require.NoError(t, err)
	claims := map[string]string{}
	require.NoError(t, json.Unmarshal(payload, &claims))
	return claims
}

func TestSignPDF_TokenClaimsInSantiagoTime(t *testing.T) {
	cases := []struct {
		name string
		now  time.Time
		want string
	}{
		{"summer time UTC-3", summer, "2026-12-18T09:05:00"},
		{"winter time UTC-4", winter, "2026-06-15T08:05:00"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var cap captured
			c, _ := newClient(t, capture(t, &cap, 200, func(sent []byte) string { return okBody(sent, []byte("s")) }),
				func(cfg *firmagob.Config) { cfg.Now = func() time.Time { return tc.now } })
			_, err := c.SignPDF(context.Background(), []byte("pdf"), validReq())
			require.NoError(t, err)
			claims := parseToken(t, cap.body["token"].(string))
			assert.Equal(t, map[string]string{
				"run": "12345678", "entity": testEntity, "purpose": "Propósito Firma", "expiration": tc.want,
			}, claims)
		})
	}
}

func TestSignPDF_TokenTTLConfigurable(t *testing.T) {
	var cap captured
	c, _ := newClient(t, capture(t, &cap, 200, func(sent []byte) string { return okBody(sent, []byte("s")) }),
		func(cfg *firmagob.Config) { cfg.TokenTTL = 30 * time.Minute })
	_, err := c.SignPDF(context.Background(), []byte("pdf"), validReq())
	require.NoError(t, err)
	assert.Equal(t, "2026-12-18T09:30:00", parseToken(t, cap.body["token"].(string))["expiration"])
}

func TestNew_Validation(t *testing.T) {
	base := firmagob.Config{BaseURL: firmagob.TestURL, APITokenKey: "k", Secret: testSecret, Entity: "e"}
	bad := map[string]func(*firmagob.Config){
		"no base url":  func(c *firmagob.Config) { c.BaseURL = "" },
		"relative url": func(c *firmagob.Config) { c.BaseURL = "/x" },
		"ftp url":      func(c *firmagob.Config) { c.BaseURL = "ftp://x" },
		"no key":       func(c *firmagob.Config) { c.APITokenKey = "" },
		"short secret": func(c *firmagob.Config) { c.Secret = "too-short" },
		"no secret":    func(c *firmagob.Config) { c.Secret = "" },
		"no entity":    func(c *firmagob.Config) { c.Entity = "" },
		"ttl over 30m": func(c *firmagob.Config) { c.TokenTTL = 31 * time.Minute },
		"negative ttl": func(c *firmagob.Config) { c.TokenTTL = -time.Second },
	}
	for name, mut := range bad {
		t.Run(name, func(t *testing.T) {
			cfg := base
			mut(&cfg)
			_, err := firmagob.New(cfg)
			require.ErrorIs(t, err, firmagob.ErrInvalidConfig)
			assert.NotContains(t, err.Error(), "s3cr3t")
		})
	}
	_, err := firmagob.New(base)
	require.NoError(t, err)
	assert.Equal(t, "https://api.firma.digital.gob.cl", firmagob.ProductionURL)
	assert.Equal(t, "https://api.firma.cert.digital.gob.cl", firmagob.TestURL)
}

func TestSignPDF_InputValidation(t *testing.T) {
	called := false
	c, _ := newClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }), nil)
	cases := map[string]struct {
		mut   func(*firmagob.Request)
		field string
	}{
		"run with dash": {func(r *firmagob.Request) { r.RUN = "12345678-5" }, "RUN"},
		"run with dots": {func(r *firmagob.Request) { r.RUN = "12.345.678" }, "RUN"},
		"run empty":     {func(r *firmagob.Request) { r.RUN = "" }, "RUN"},
		"run too long":  {func(r *firmagob.Request) { r.RUN = "1234567890" }, "RUN"},
		"run with K":    {func(r *firmagob.Request) { r.RUN = "1234567K" }, "RUN"},
		"purpose empty": {func(r *firmagob.Request) { r.Purpose = "" }, "Purpose"},
		"description":   {func(r *firmagob.Request) { r.Description = "" }, "Description"},
		"otp bad chars": {func(r *firmagob.Request) { r.OTP = "12 34\r\n" }, "OTP"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			req := validReq()
			tc.mut(&req)
			_, err := c.SignPDF(context.Background(), []byte("pdf"), req)
			require.ErrorIs(t, err, firmagob.ErrInvalidInput)
			assert.Contains(t, err.Error(), tc.field)
			assert.NotContains(t, err.Error(), "12 34")
			assert.NotContains(t, err.Error(), testOTP)
		})
	}
	_, err := c.SignPDF(context.Background(), nil, validReq())
	require.ErrorIs(t, err, firmagob.ErrInvalidInput)
	assert.False(t, called, "invalid input never reaches the server")
}

func TestSignPDF_RequestOverFiveMBRefusedWithoutCall(t *testing.T) {
	called := false
	c, _ := newClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }), nil)
	_, err := c.SignPDF(context.Background(), bytes.Repeat([]byte("a"), 4<<20), validReq()) // base64 > 5 MB
	require.ErrorIs(t, err, firmagob.ErrRequestTooLarge)
	assert.False(t, called)
}

func TestSignPDF_RequestOverFiveMillionBytesRefusedWithoutCall(t *testing.T) {
	// "5 MB" is read as 5,000,000 bytes: a body between that and 5 MiB must
	// not be sent on the chance that FirmaGob counts in mebibytes.
	called := false
	c, _ := newClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }), nil)
	_, err := c.SignPDF(context.Background(), bytes.Repeat([]byte("a"), 3_825_000), validReq()) // base64 5,100,000 bytes
	require.ErrorIs(t, err, firmagob.ErrRequestTooLarge)
	assert.False(t, called)
}

func TestSignPDF_StatusMapping(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		is     []error
		isNot  []error
	}{
		{"400", 400, `{"status":400,"error":"Aplicación no existe en la RA"}`, []error{firmagob.ErrRejected}, []error{firmagob.ErrOTPInvalid, firmagob.ErrUnavailable}},
		{"404", 404, `{"status":404,"error":"Datos incompletos"}`, []error{firmagob.ErrRejected}, []error{firmagob.ErrUnavailable}},
		{"400 otp message", 400, `{"status":400,"error":"Debe ingresar un código OTP Válido"}`, []error{firmagob.ErrOTPInvalid, firmagob.ErrRejected}, nil},
		{"412", 412, `{"status":401,"error":"Verificaciòn de OTP fallido"}`, []error{firmagob.ErrOTPInvalid, firmagob.ErrRejected}, []error{firmagob.ErrOTPLocked}},
		{"body status 401", 403, `{"status":401,"error":"El OTP ingresado no es válido"}`, []error{firmagob.ErrOTPInvalid, firmagob.ErrRejected}, nil},
		{"429", 429, `{"status":429,"error":"Ha excedido el número máximo de intentos de OTP. Intente mas tarde"}`, []error{firmagob.ErrOTPLocked, firmagob.ErrRejected}, []error{firmagob.ErrOTPInvalid}},
		{"500", 500, `{"status":500,"error":"boom"}`, []error{firmagob.ErrUnavailable}, []error{firmagob.ErrRejected}},
		{"503 relaying body status 401", 503, `{"status":401,"error":"upstream"}`, []error{firmagob.ErrUnavailable}, []error{firmagob.ErrOTPInvalid, firmagob.ErrRejected}},
		{"502", 502, `bad gateway`, []error{firmagob.ErrUnavailable}, nil},
		{"503", 503, ``, []error{firmagob.ErrUnavailable}, nil},
		{"504", 504, ``, []error{firmagob.ErrUnavailable}, nil},
		{"413", 413, `Request Entity Too Large`, []error{firmagob.ErrRequestTooLarge, firmagob.ErrRejected}, []error{firmagob.ErrUnavailable, firmagob.ErrUnexpectedStatus}},
		{"418", 418, `teapot`, []error{firmagob.ErrUnexpectedStatus}, []error{firmagob.ErrRejected, firmagob.ErrUnavailable}},
		{"202", 202, `{}`, []error{firmagob.ErrUnexpectedStatus}, []error{firmagob.ErrUnavailable}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var cap captured
			c, _ := newClient(t, capture(t, &cap, tc.status, func([]byte) string { return tc.body }), nil)
			_, err := c.SignPDF(context.Background(), []byte("pdf"), validReq())
			require.Error(t, err)
			for _, e := range tc.is {
				assert.ErrorIs(t, err, e)
			}
			for _, e := range tc.isNot {
				assert.NotErrorIs(t, err, e)
			}
			assertNoSecrets(t, err, cap)
		})
	}
}

func assertNoSecrets(t *testing.T, err error, cap captured) {
	t.Helper()
	msg := err.Error()
	assert.NotContains(t, msg, testSecret)
	assert.NotContains(t, msg, testOTP)
	if tok, ok := cap.body["token"].(string); ok {
		assert.NotContains(t, msg, tok)
	}
}

func TestSignPDF_ErrorTextKeptBoundedAndScrubbed(t *testing.T) {
	var cap captured
	long := strings.Repeat("x", 5000)
	c, _ := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &cap.body)
		tok := cap.body["token"].(string)
		w.WriteHeader(400)
		// FirmaGob echoes the token in "token : xxxxxxx no valido".
		_, _ = fmt.Fprintf(w, `{"status":400,"error":"token : %s no valido, favor revise su secret. otp %s %s %s"}`, tok, testOTP, testSecret, long)
	}), nil)
	_, err := c.SignPDF(context.Background(), []byte("pdf"), validReq())
	require.ErrorIs(t, err, firmagob.ErrRejected)
	assertNoSecrets(t, err, cap)
	assert.Contains(t, err.Error(), "no valido")
	assert.Less(t, len(err.Error()), 1024)
}

func TestSignPDF_ResponseValidation(t *testing.T) {
	pdf := []byte("pdf")
	good := base64.StdEncoding.EncodeToString([]byte("signed"))
	file := func(content, status, checksum string) string {
		return fmt.Sprintf(`{"files":[{"content":%q,"status":%q,"checksum_original":%q}]%%s}`, content, status, checksum)
	}
	withMeta := func(f, meta string) string { return fmt.Sprintf(f, meta) }
	cases := map[string]struct {
		body string
		is   error
	}{
		"checksum mismatch": {withMeta(file(good, "OK", "deadbeef"), ""), firmagob.ErrInvalidResponse},
		"status not OK":     {withMeta(file(good, "ERROR", sha(pdf)), ""), firmagob.ErrRejected},
		"empty content":     {withMeta(file("", "OK", sha(pdf)), ""), firmagob.ErrInvalidResponse},
		"bad base64":        {withMeta(file("!!notbase64!!", "OK", sha(pdf)), ""), firmagob.ErrInvalidResponse},
		"otpExpired":        {withMeta(file(good, "OK", sha(pdf)), `,"metadata":{"otpExpired":true}`), firmagob.ErrOTPInvalid},
		"OTP_expired":       {withMeta(file(good, "OK", sha(pdf)), `,"metadata":{"OTP_expired":true}`), firmagob.ErrOTPInvalid},
		"no files":          {`{"files":[]}`, firmagob.ErrInvalidResponse},
		"not json":          {`<html>`, firmagob.ErrInvalidResponse},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var cap captured
			c, _ := newClient(t, capture(t, &cap, 200, func([]byte) string { return tc.body }), nil)
			_, err := c.SignPDF(context.Background(), pdf, validReq())
			require.ErrorIs(t, err, tc.is)
			assertNoSecrets(t, err, cap)
		})
	}
}

func TestSignPDF_ToleratesUnknownFieldsAndUppercaseChecksum(t *testing.T) {
	pdf := []byte("pdf")
	body := fmt.Sprintf(`{"session_token":"z","extra":1,"files":[{"content":%q,"status":"OK","checksum_original":%q,"novel":true}],"metadata":{"OTP_expired":false}}`,
		base64.StdEncoding.EncodeToString([]byte("signed")), strings.ToUpper(sha(pdf)))
	var cap captured
	c, _ := newClient(t, capture(t, &cap, 200, func([]byte) string { return body }), nil)
	out, err := c.SignPDF(context.Background(), pdf, validReq())
	require.NoError(t, err)
	assert.Equal(t, []byte("signed"), out)
}

func TestSignPDF_OversizedResponse(t *testing.T) {
	var cap captured
	c, _ := newClient(t, capture(t, &cap, 200, func([]byte) string { return strings.Repeat("a", 2048) }),
		func(cfg *firmagob.Config) { cfg.MaxResponseBytes = 1024 })
	_, err := c.SignPDF(context.Background(), []byte("pdf"), validReq())
	require.ErrorIs(t, err, firmagob.ErrResponseTooLarge)
	assert.ErrorIs(t, err, firmagob.ErrInvalidResponse, "FirmaGob already answered 200: whether it signed is unknown")
	assert.NotErrorIs(t, err, firmagob.ErrUnavailable)
}

func TestSignPDF_TimeoutAndCancelAreUnavailable(t *testing.T) {
	release := make(chan struct{})
	c, _ := newClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }),
		func(cfg *firmagob.Config) { cfg.Timeout = 50 * time.Millisecond })
	t.Cleanup(func() { close(release) })
	_, err := c.SignPDF(context.Background(), []byte("pdf"), validReq())
	require.ErrorIs(t, err, firmagob.ErrUnavailable)
	assert.NotErrorIs(t, err, firmagob.ErrRejected)
	assertNoSecrets(t, err, captured{})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = c.SignPDF(ctx, []byte("pdf"), validReq())
	require.ErrorIs(t, err, firmagob.ErrUnavailable)
	require.True(t, errors.Is(err, context.Canceled))
}

func TestConfigAndRequest_PrintingRedactsSecrets(t *testing.T) {
	cfg := firmagob.Config{BaseURL: firmagob.TestURL, APITokenKey: testKey, Secret: testSecret, Entity: testEntity}
	req := validReq()
	c, err := firmagob.New(cfg)
	require.NoError(t, err)
	for _, v := range []any{cfg, &cfg, req, &req, c, c.Signer(req)} {
		for _, f := range []string{"%v", "%+v", "%#v", "%s"} {
			out := fmt.Sprintf(f, v)
			assert.NotContains(t, out, testSecret, f)
			assert.NotContains(t, out, testKey, f)
			assert.NotContains(t, out, testOTP, f)
		}
	}
}

func TestSigner_BindsRequestAndSatisfiesPort(t *testing.T) {
	var cap captured
	c, _ := newClient(t, capture(t, &cap, 200, func(sent []byte) string { return okBody(sent, []byte("signed")) }), nil)
	var s document.Signer = c.Signer(validReq()) //nolint:staticcheck // explicit: pins the port

	out, err := s.Sign(context.Background(), []byte("pdf"))
	require.NoError(t, err)
	assert.Equal(t, []byte("signed"), out)
	assert.Equal(t, []string{testOTP}, cap.otp)
}

func TestSignPDF_NeverFollowsRedirects(t *testing.T) {
	for name, injected := range map[string]bool{"default client": false, "injected client": true} {
		t.Run(name, func(t *testing.T) {
			var hit atomic.Bool
			other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit.Store(true) }))
			t.Cleanup(other.Close)
			c, _ := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, other.URL+"/steal", http.StatusTemporaryRedirect)
			}), func(cfg *firmagob.Config) {
				if !injected {
					cfg.HTTPClient = nil
				} else {
					cfg.HTTPClient = &http.Client{}
				}
			})
			_, err := c.SignPDF(context.Background(), []byte("pdf"), validReq())
			require.ErrorIs(t, err, firmagob.ErrUnexpectedStatus)
			assert.False(t, hit.Load(), "the request, its body and the OTP header must not reach the redirect target")
		})
	}
}

func TestSignPDF_ErrorTextScrubsAPIKeyAndTokenSegments(t *testing.T) {
	var cap captured
	c, _ := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &cap.body)
		parts := strings.Split(cap.body["token"].(string), ".")
		w.WriteHeader(400)
		_, _ = fmt.Fprintf(w, `{"status":400,"error":"app %s firma %s datos %s"}`, testKey, parts[2], parts[1])
	}), nil)
	_, err := c.SignPDF(context.Background(), []byte("pdf"), validReq())
	require.ErrorIs(t, err, firmagob.ErrRejected)
	parts := strings.Split(cap.body["token"].(string), ".")
	assert.NotContains(t, err.Error(), testKey)
	assert.NotContains(t, err.Error(), parts[1])
	assert.NotContains(t, err.Error(), parts[2])
}

func TestSignPDF_BodyReadFailureAfter200IsOutcomeUnknown(t *testing.T) {
	c, _ := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Length", "100000")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"files":[{"content":"`)
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}), nil)
	_, err := c.SignPDF(context.Background(), []byte("pdf"), validReq())
	require.ErrorIs(t, err, firmagob.ErrInvalidResponse)
	assert.NotErrorIs(t, err, firmagob.ErrUnavailable, "FirmaGob already answered 200: a retry could sign twice")
}

func TestNew_RefusesPlainHTTPExceptLoopback(t *testing.T) {
	base := firmagob.Config{APITokenKey: testKey, Secret: testSecret, Entity: testEntity}
	for _, u := range []string{"http://api.firma.digital.gob.cl", "http://10.0.0.5:8080"} {
		cfg := base
		cfg.BaseURL = u
		_, err := firmagob.New(cfg)
		require.ErrorIs(t, err, firmagob.ErrInvalidConfig, u)
	}
	for _, u := range []string{"http://127.0.0.1:9", "http://localhost:9", "http://[::1]:9", firmagob.TestURL} {
		cfg := base
		cfg.BaseURL = u
		_, err := firmagob.New(cfg)
		require.NoError(t, err, u)
	}
}
