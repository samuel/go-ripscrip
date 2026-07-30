package bgifont

import (
	"bytes"
	"testing"
)

// TestLoadTruncated checks that Load rejects short or corrupt input instead of
// panicking. Load is exported API so it can be handed arbitrary bytes.
func TestLoadTruncated(t *testing.T) {
	// A minimal well-formed-ish prefix that gets past the magic and description.
	full := make([]byte, 0x100)
	copy(full, magic[:])
	full[8] = 26     // end of description
	full[9] = 0x80   // header size low byte
	full[16] = 0x01  // minimum major version
	full[0x80] = '+' // stroke font signature
	full[0x81] = 1   // one character
	full[0x84] = 'A' // first character

	for n := range len(full) {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("Load of %d bytes panicked: %v", n, r)
				}
			}()
			if _, err := Load(bytes.NewReader(full[:n])); err == nil {
				t.Errorf("Load of %d truncated bytes succeeded, expected an error", n)
			}
		}()
	}
}
