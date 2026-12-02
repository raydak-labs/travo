package main

import (
	"bytes"
	"testing"
)

func TestPrintPOSIXTimezone(t *testing.T) {
	tests := []struct {
		name     string
		wantCode int
		wantOut  string
	}{
		{"UTC", 0, "GMT0\n"},
		{"Europe/Berlin", 0, "CET-1CEST,M3.5.0,M10.5.0/3\n"},
		{"America/New_York", 0, "EST5EDT,M3.2.0,M11.1.0\n"},
		{"Mars/Olympus", 1, ""},
	}
	for _, tt := range tests {
		var buf bytes.Buffer
		if got := printPOSIXTimezone(&buf, tt.name); got != tt.wantCode {
			t.Errorf("printPOSIXTimezone(%q) = %d, want %d", tt.name, got, tt.wantCode)
		}
		if got := buf.String(); got != tt.wantOut {
			t.Errorf("printPOSIXTimezone(%q) output = %q, want %q", tt.name, got, tt.wantOut)
		}
	}
}
