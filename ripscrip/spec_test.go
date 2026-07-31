package ripscrip

import (
	"slices"
	"testing"
)

// TestCommandFlags pins the per-command metadata in the command table against
// the "Uses X: YES/NO" lines in docs/ripsc154/ripscrip.txt.
//
// Nothing reads these flags today — they document what each command depends on.
// They were transcribed by hand and had drifted badly: 44 values across the eight
// flags disagreed with the spec, mostly commands that recorded them as comments
// instead of fields. This test is what stops that happening again, and has to be
// updated deliberately if the table changes.
//
// Two commands the spec marks as viewport-using are absent from the table
// entirely and so cannot appear below: RIP_LOAD_ICON (level 1, "I") and
// RIP_OVAL_PIE_SLICE (level 0, "i") are not implemented.
func TestCommandFlags(t *testing.T) {
	tests := []struct {
		flag string
		get  func(c *commandInfo) bool
		want []string
	}{
		{flag: "DrawColor", get: func(c *commandInfo) bool { return c.usesDrawColor }, want: []string{
			"RIP_ARC", "RIP_BEZIER", "RIP_CIRCLE", "RIP_COLOR", "RIP_FILLED_OVAL", "RIP_FILLED_POLYGON",
			"RIP_LINE", "RIP_ONE_PALETTE", "RIP_OVAL", "RIP_OVAL_ARC", "RIP_OVAL_PIE_SLICE",
			"RIP_PIE_SLICE", "RIP_PIXEL", "RIP_POLYGON", "RIP_POLYLINE", "RIP_READ_SCENE",
			"RIP_RECTANGLE", "RIP_REGION_TEXT", "RIP_SET_PALETTE", "RIP_TEXT", "RIP_TEXT_XY",
		}},
		{flag: "LinePattern", get: func(c *commandInfo) bool { return c.usesLinePattern }, want: []string{
			"RIP_BEZIER", "RIP_FILLED_POLYGON", "RIP_LINE", "RIP_LINE_STYLE", "RIP_POLYGON",
			"RIP_POLYLINE", "RIP_READ_SCENE", "RIP_RECTANGLE",
		}},
		{flag: "LineThick", get: func(c *commandInfo) bool { return c.usesLineThick }, want: []string{
			"RIP_ARC", "RIP_BEZIER", "RIP_CIRCLE", "RIP_FILLED_OVAL", "RIP_FILLED_POLYGON", "RIP_LINE",
			"RIP_LINE_STYLE", "RIP_OVAL", "RIP_OVAL_ARC", "RIP_OVAL_PIE_SLICE", "RIP_PIE_SLICE",
			"RIP_POLYGON", "RIP_POLYLINE", "RIP_READ_SCENE", "RIP_RECTANGLE",
		}},
		{flag: "FillColor", get: func(c *commandInfo) bool { return c.usesFillColor }, want: []string{
			"RIP_BAR", "RIP_FILL", "RIP_FILLED_OVAL", "RIP_FILLED_POLYGON", "RIP_FILL_PATTERN",
			"RIP_FILL_STYLE", "RIP_OVAL_PIE_SLICE", "RIP_PIE_SLICE", "RIP_READ_SCENE",
		}},
		{flag: "FillPattern", get: func(c *commandInfo) bool { return c.usesFillPattern }, want: []string{
			"RIP_BAR", "RIP_FILL", "RIP_FILLED_OVAL", "RIP_FILLED_POLYGON", "RIP_FILL_PATTERN",
			"RIP_FILL_STYLE", "RIP_OVAL_PIE_SLICE", "RIP_PIE_SLICE", "RIP_READ_SCENE",
		}},
		{flag: "WriteMode", get: func(c *commandInfo) bool { return c.usesWriteMode }, want: []string{
			"RIP_BEZIER", "RIP_FILLED_POLYGON", "RIP_LINE", "RIP_POLYGON", "RIP_POLYLINE",
			"RIP_READ_SCENE", "RIP_RECTANGLE", "RIP_REGION_TEXT", "RIP_TEXT", "RIP_TEXT_XY",
			"RIP_WRITE_MODE",
		}},
		{flag: "FontSizes", get: func(c *commandInfo) bool { return c.usesFontSizes }, want: []string{
			"RIP_BUTTON", "RIP_FONT_STYLE", "RIP_READ_SCENE", "RIP_REGION_TEXT", "RIP_TEXT",
			"RIP_TEXT_XY",
		}},
		{flag: "Viewport", get: func(c *commandInfo) bool { return c.usesViewport }, want: []string{
			"RIP_ARC", "RIP_BAR", "RIP_BEGIN_TEXT", "RIP_BEZIER", "RIP_BUTTON", "RIP_CIRCLE",
			"RIP_END_TEXT", "RIP_FILL", "RIP_FILLED_OVAL", "RIP_FILLED_POLYGON", "RIP_GET_IMAGE",
			"RIP_LINE", "RIP_LOAD_ICON", "RIP_MOUSE", "RIP_MOVE", "RIP_OVAL", "RIP_OVAL_ARC",
			"RIP_OVAL_PIE_SLICE", "RIP_PIE_SLICE",
			"RIP_PIXEL", "RIP_POLYGON", "RIP_POLYLINE", "RIP_PUT_IMAGE", "RIP_RECTANGLE",
			"RIP_REGION_TEXT", "RIP_TEXT", "RIP_TEXT_XY",
		}},
	}
	for _, tc := range tests {
		t.Run(tc.flag, func(t *testing.T) {
			var got []string
			for _, c := range commands {
				if tc.get(c) {
					got = append(got, c.name)
				}
			}
			slices.Sort(got)
			for _, name := range got {
				if !slices.Contains(tc.want, name) {
					t.Errorf("%s is set on %s, which the spec says it should not be", tc.flag, name)
				}
			}
			for _, name := range tc.want {
				if !slices.Contains(got, name) {
					t.Errorf("%s is missing from %s", tc.flag, name)
				}
			}
		})
	}
}

// TestCommandNamesUnique checks the table has no duplicate command names, which
// would make the flag lists above ambiguous.
func TestCommandNamesUnique(t *testing.T) {
	seen := make(map[string]commandKey, len(commands))
	for k, c := range commands {
		if prev, ok := seen[c.name]; ok {
			t.Errorf("%s is registered twice: level %d %q and level %d %q",
				c.name, prev.level, prev.cmd, k.level, k.cmd)
		}
		seen[c.name] = k
	}
}
