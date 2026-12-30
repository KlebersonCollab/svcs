package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestCLIHelpAndVersion(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantOut  string
	}{
		{
			name:     "help flag",
			args:     []string{"--help"},
			wantCode: 0,
			wantOut:  "svcs",
		},
		{
			name:     "version command",
			args:     []string{"version"},
			wantCode: 0,
			wantOut:  "svcs v",
		},
		{
			name:     "ui help flag",
			args:     []string{"ui", "--help"},
			wantCode: 0,
			wantOut:  "Listen address for SVCS Cockpit UI",
		},
		{
			name:     "init help flag",
			args:     []string{"init", "--help"},
			wantCode: 0,
			wantOut:  "no-hooks",
		},
		{
			name:     "sync help flag",
			args:     []string{"sync", "--help"},
			wantCode: 0,
			wantOut:  "allow-unverified",
		},
		{
			name:     "serve help flag",
			args:     []string{"serve", "--help"},
			wantCode: 0,
			wantOut:  "config.json",
		},
		{
			name:     "unknown command",
			args:     []string{"unknown-cmd"},
			wantCode: 1,
			wantOut:  "unknown command",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			code := run(tc.args, &out)
			if code != tc.wantCode {
				t.Fatalf("run(%v) code = %d, want %d; output=%q", tc.args, code, tc.wantCode, out.String())
			}
			if !strings.Contains(out.String(), tc.wantOut) {
				t.Fatalf("run(%v) output = %q, want substring %q", tc.args, out.String(), tc.wantOut)
			}
		})
	}
}
