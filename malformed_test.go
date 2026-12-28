package ripscrip

import (
	"strings"
	"testing"
	"time"
)

// TestRenderMalformed checks that truncated or out-of-range input is rejected
// with an error rather than panicking or looping forever.
func TestRenderMalformed(t *testing.T) {
	tests := []struct {
		name  string
		input string
		// wantErr is false for input that is malformed but still renderable.
		// Out-of-range drawing state is logged and clamped rather than aborting
		// the scene; only input that can't be parsed is an error.
		wantErr bool
	}{
		{name: "empty command", input: "!|", wantErr: true},
		{name: "level without a command", input: "!|1|c0F", wantErr: true},
		{name: "truncated line", input: "!|L01", wantErr: true},
		{name: "truncated circle", input: "!|C0", wantErr: true},
		{name: "truncated polygon count", input: "!|P0", wantErr: true},
		{name: "truncated polygon point", input: "!|P02000", wantErr: true},
		{name: "palette out of range", input: "!|Q" + strings.Repeat("ZZ", 16)},
		{name: "one palette out of range", input: "!|aZZZZ"},
		{name: "color out of range", input: "!|cZZ"},
		{name: "unknown font", input: "!|YZZ0004000"},
		{name: "bezier with zero segments", input: "!|Z0000BBBBCCCC444400"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			done := make(chan error, 1)
			go func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("panic: %v", r)
						done <- nil
					}
				}()
				_, err := Render(t.Context(), strings.NewReader(tc.input))
				done <- err
			}()
			select {
			case err := <-done:
				if tc.wantErr && err == nil {
					t.Errorf("Render(%q) succeeded, expected an error", tc.input)
				} else if !tc.wantErr && err != nil {
					t.Errorf("Render(%q) = %v, expected success", tc.input, err)
				}
			case <-time.After(10 * time.Second):
				t.Fatalf("Render(%q) did not return", tc.input)
			}
		})
	}
}
