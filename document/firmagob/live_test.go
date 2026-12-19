//go:build firmagob_live

package firmagob_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kafeiih/vogel/document/firmagob"
)

// TestLive_SignDesatendida signs a minimal PDF against the FirmaGob TEST
// environment (firma desatendida only: no OTP). Run it with
//
//	go test -tags firmagob_live -run TestLive ./document/firmagob/
//
// and FIRMAGOB_API_TOKEN_KEY, FIRMAGOB_SECRET, FIRMAGOB_ENTITY, FIRMAGOB_RUN
// and FIRMAGOB_PURPOSE set (the values come from the manual's test section or
// from your own RA registration; none is stored in this repository).
func TestLive_SignDesatendida(t *testing.T) {
	env := map[string]string{}
	for _, k := range []string{"FIRMAGOB_API_TOKEN_KEY", "FIRMAGOB_SECRET", "FIRMAGOB_ENTITY", "FIRMAGOB_RUN", "FIRMAGOB_PURPOSE"} {
		v := os.Getenv(k)
		if v == "" {
			t.Skipf("%s is not set", k)
		}
		env[k] = v
	}
	c, err := firmagob.New(firmagob.Config{
		BaseURL: firmagob.TestURL, APITokenKey: env["FIRMAGOB_API_TOKEN_KEY"],
		Secret: env["FIRMAGOB_SECRET"], Entity: env["FIRMAGOB_ENTITY"], Timeout: time.Minute,
	})
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	signed, err := c.SignPDF(ctx, minimalPDF(), firmagob.Request{
		RUN: env["FIRMAGOB_RUN"], Purpose: env["FIRMAGOB_PURPOSE"], Description: "vogel live test",
	})
	require.NoError(t, err)
	require.True(t, bytes.HasPrefix(signed, []byte("%PDF-")), "signed content is a PDF")
}

// minimalPDF builds a one-page PDF with a valid xref table.
func minimalPDF() []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] >>",
	}
	offsets := make([]int, len(objs))
	for i, o := range objs {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}
