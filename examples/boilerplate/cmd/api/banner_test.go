package main

import (
	"bytes"
	"testing"
)

func TestPrintBannerOnlyOnATerminal(t *testing.T) {
	var buf bytes.Buffer
	printBanner(&buf, false)
	if buf.Len() != 0 {
		t.Fatalf("printed the banner without a terminal:\n%s", buf.String())
	}
	printBanner(&buf, true)
	if got, want := buf.String(), "\n"+banner+"\n\n"; got != want {
		t.Fatalf("banner = %q, want %q", got, want)
	}
}
