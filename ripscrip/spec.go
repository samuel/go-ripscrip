package ripscrip

import (
	"fmt"
	"image"
	"reflect"
	"strconv"
	"strings"
	"sync"
)

type commandKey struct {
	level int
	cmd   byte
}

// type argument struct {
// 	name string
// 	size int
// }

type commandInfo struct {
	name            string
	function        string
	usesDrawColor   bool
	usesLinePattern bool
	usesLineThick   bool
	usesFillColor   bool
	usesFillPattern bool
	usesWriteMode   bool
	usesFontSizes   bool
	usesViewport    bool
	st              Command
}

// Command is a RIPScrip command.
type Command any

// RawText is any text that is not a RIPScrip command.
type RawText struct {
	Text string
}

// ResetWindows clears Graphics/Text Windows & reset to full screen.
//
// This command will set the Text Window to a full 80x43 EGA hi-res text
// mode, place the cursor in the upper left corner, clear the screen,
// and zoom the Graphics Window to full 640x350 EGA screen.  Both
// windows are filled with the current graphics background color.  Also, > v1.54
// all Mouse Regions and Mouse Buttons are deleted and the Clipboard is  > v1.54
// erased.  A system One might use this function before entering a text  > v1.54
// only mode that does not support RIP commands.  This command will also
// restore the default 16-color RIP palette (see RIP_SET_PALETTE below).
type ResetWindows struct{}

type EraseWindow struct{}

type EraseView struct{}

type Color struct {
	Color int `ripscrip:"2"`
}

type SetPalette struct {
	Palette [16]int `ripscrip:"2"`
}

type OnePalette struct {
	Color int `ripscrip:"2"`
	Value int `ripscrip:"2"`
}

type KillMouseFields struct{}

type Mouse struct {
	Num      int    `ripscrip:"2"`
	X0, Y0   int    `ripscrip:"2"`
	X1, Y1   int    `ripscrip:"2"`
	Clk, Clr int    `ripscrip:"1"`
	Res      int    `ripscrip:"5"`
	Text     string `ripscrip:"-1"`
}

// TextWindow defines the size and location of the Text Window.
//
// This command specifies the dimensions of the virtual TTY window that
// will display all ASCII/ANSI (non-RIPscrip) data coming across the
// connection.  (x0,y0) defines the upper-left corner of the window in
// text-based character- cell coordinates.  (x1,y1) defines the
// lower-right corner of the window (inclusive).  There may be two
// simultaneous windows on the screen, one for TTY text, and one for the
// display of RIPscrip graphics (a viewport), and they may overlap.
//
// Bytes received over the modem are first checked for RIPscrip
// commands.  All bytes that don't conform to the RIPscrip syntax are
// treated as ANSI/ASCII and displayed in the TTY window (if defined).
// User keystrokes that are echoed by the BBS would also appear in the
// text window by this scheme.
//
// The text window may be made invisible, ignoring all non-RIPscrip
// bytes, by setting all RIP_TEXT_WINDOW parameters to zero (0).  The X
// and Y parameters ranges vary depending on the setting of the <size>
// parameter which governs the font size used for the output text. Valid
// settings for the <size> parameter and the ranges for X/Y values are
// as follows:
//
//	Size   Font Size   X Range  Y Range
//	------------------------------------------
//	 0     8x8          0-79     0-42
//	 1     7x8          0-90     0-42
//	 2     8x14         0-79     0-24
//	 3     7x14         0-90     0-24
//	 4     16x14        0-39     0-24
//
// The <wrap> parameter applies to both the horizontal and vertical
// dimensions.  If <wrap> is set to 1, then any text that extends beyond
// the right margin of the window will wrap to the next line of the
// window, scrolling the window up if necessary.  If <wrap> is 0, then
// any text going beyond the right margin is truncated and no scrolling
// is performed; the cursor remains at the right margin.
//
// NOTE:  If the text window currently being defined is identical to the
//
//	currently defined text window, the cursor will not be
//	relocated to the upper-left corner of the window. The only
//	aspect of the text window that can be different and still be
//	deemed "identical" is the <wrap> parameter.  For the current
//	and new text windows to be considered identical, the
//	parameters <x0>, <y0>, <x1>, <y1> and <size> must be the same.
type TextWindow struct {
	X0, Y0 int `ripscrip:"2"`
	X1, Y1 int `ripscrip:"2"`
	Wrap   int `ripscrip:"1"`
	Size   int `ripscrip:"1"`
}

// Viewport defines the (X,Y) pixel boundaries of the RIPscrip
// graphics window, which will contain all RIPscrip graphics output.
// ASCII/ANSI text will be displayed in the virtual TTY window defined
// by the RIP_TEXT_WINDOW command above.  (x0,y0) defines the upper-left
// corner of the graphics viewport, and (x1,y1) defines the lower-right
// corner (inclusive).  The viewport may be disabled, so RIPscrip
// graphics commands are ignored, by setting all parameters to zero (0).
//
// Graphics displayed in the viewport are "truncated" at this rectangular
// border, meaning if a circle would normally extend outside one of the
// borders, it will be chopped, only displaying the portion of the
// circle that is contained inside the viewport boundaries.
//
// Coordinates are specified based on a 640x350 pixel resolution, meaning
// X can be anywhere from 0 - 639, and Y can be anywhere from 0 - 349.
// x0 must be less than x1 and y0 must be less than y1 unless all
// parameters are set to zero, indicating that the graphics window is
// disabled.
type Viewport struct {
	X0, Y0 int `ripscrip:"2"`
	X1, Y1 int `ripscrip:"2"`
}

type Bar struct {
	X0, Y0 int `ripscrip:"2"`
	X1, Y1 int `ripscrip:"2"`
}

type Line struct {
	X0, Y0 int `ripscrip:"2"`
	X1, Y1 int `ripscrip:"2"`
}

type Move struct {
	X, Y int `ripscrip:"2"`
}

type PolyLine struct {
	Points []Point `ripscrip:"2"` // TODO: XY size
}

type Oval struct {
	XCenter, YCenter     int `ripscrip:"2"` // TODO: XY size
	StartAngle, EndAngle int `ripscrip:"2"`
	XRadius, YRadius     int `ripscrip:"2"` // TODO: XY size
}

type Arc struct {
	XCenter, YCenter     int `ripscrip:"2"` // TODO: XY size
	StartAngle, EndAngle int `ripscrip:"2"`
	Radius               int `ripscrip:"2"` // TODO: XY size
}

type OvalArc struct {
	XCenter, YCenter     int `ripscrip:"2"` // TODO: XY size
	StartAngle, EndAngle int `ripscrip:"2"`
	XRadius, YRadius     int `ripscrip:"2"` // TODO: XY size
}

type PieSlice struct {
	X, Y                 int `ripscrip:"2"` // TODO: XY size
	StartAngle, EndAngle int `ripscrip:"2"`
	Radius               int `ripscrip:"2"`
}

type OvalPieSlice struct {
	X, Y                 int `ripscrip:"2"` // TODO: XY size
	StartAngle, EndAngle int `ripscrip:"2"`
	XRadius, YRadius     int `ripscrip:"2"` // TODO: XY size
}

type Circle struct {
	XCenter, YCenter int `ripscrip:"2"`
	Radius           int `ripscrip:"2"`
}

type FilledOval struct {
	XCenter, YCenter int `ripscrip:"2"`
	XRadius, YRadius int `ripscrip:"2"`
}

type Rectangle struct {
	X0, Y0 int `ripscrip:"2"`
	X1, Y1 int `ripscrip:"2"`
}

type Bezier struct {
	X0, Y0 int `ripscrip:"2"`
	X1, Y1 int `ripscrip:"2"`
	X2, Y2 int `ripscrip:"2"`
	X3, Y3 int `ripscrip:"2"`
	Cnt    int `ripscrip:"2"`
}

type Polygon struct {
	Points []Point `ripscrip:"2"`
}

type FilledPolygon struct {
	Points []Point `ripscrip:"2"`
}

type Point struct {
	X, Y int `ripscrip:"2"` // TODO: XY size
}

// func (p Point) pt() image.Point {
// 	return image.Point{X: p.X, Y: p.Y}
// }

// In reports whether p is in r.
func (p Point) In(r image.Rectangle) bool {
	return r.Min.X <= p.X && p.X < r.Max.X && r.Min.Y <= p.Y && p.Y < r.Max.Y
}

// Add returns the vector p+q.
func (p Point) Add(q Point) Point {
	return Point{p.X + q.X, p.Y + q.Y}
}

type Pixel struct {
	X, Y int `ripscrip:"2"` // TODO: XY size
}

type WriteMode byte

const (
	// WriteModeNormal is the default drawing mode (overwrite)
	WriteModeNormal WriteMode = 0
	// WriteModeXOR is Exclusive-OR drawing mode
	WriteModeXOR WriteMode = 1
	// WriteModeOR is logical OR drawing mode (> v2.A1)
	WriteModeOR WriteMode = 2
	// WriteModeAND is logical AND drawing mode (> v2.A1)
	WriteModeAND WriteMode = 3
	// WriteModeNOT is inverse drawing mode (> v2.A1)
	WriteModeNOT WriteMode = 4
)

type SetWriteMode struct {
	Mode WriteMode `ripscrip:"2"`
}

type TextVariable struct {
	// TODO: how to encode this properly? It shows up as "$NAME$"
	Name string
}

// FillStyle sets current fill style (predefined) & fill color.
//
// This command defines the current fill pattern and fill color for use
// in subsequent graphics fill operations.  There are twelve (12)
// predefined fill patterns.  They are:
//
//	Pattern  Description                 Example       Misc
//	�����������������������������������������������������������������
//	  00     Fill with background color                (color #0)
//	  01     Solid Fill                  �����������   (fill color)
//	  02     Line Fill                   -----------   (thick lines)
//	  03     Light Slash Fill            /  /  /  /    (thin lines)
//	  04     Normal Slash Fill           // // // //   (thick lines)
//	  05     Normal Backslash Fill       \\ \\ \\ \\   (thick lines)
//	  06     Light Backslash Fill        \  \  \  \    (thin lines)
//	  07     Light Hatch Fill            ###########   (thin lines)
//	  08     Heavy Cross Hatch Fill      XXXXXXXXXXX   (thin lines)
//	  09     Interleaving Line Fill      +-+-+-+-+-+   (thin lines)
//	  0A     Widely spaced dot fill      . : . : . :   (pixels only)
//	  0B     Closely spaced dot fill     :::::::::::   (pixels only)
//
// The <color> parameter is the fill color for subsequent fill commands.
// The "active" pixels of the pattern become this color.  The "inactive"
// pixels become the current pen background color.  Fill pattern 00 will > v2.A3
// set the entire fill area to the background color.  (In this case, the
// fill color doesn't matter).
//
// The <color> parameter of this command serves two purposes depending   > v2.A0
// on what Color Mode is currently set.  The default mode, Color Map     > v2.A0
// mode, signifies that the color parameter of this command will use the > v2.A0
// parameter as an index into the 256 color Drawing Palette color        > v2.A0
// mapping table.  In this mode, this parameter will use the current     > v2.A0
// Base Math set by the global RIP_SET_BASE_MATH command.                > v2.A0
//
// In Direct RGB Color Mode, the color parameter will be a four-digit    > v2.A0
// UltraNum (regardless of the current Base Math setting).  This numeric > v2.A0
// value will be an encoded RGB value, allowing you to set arbitrary RGB > v2.A0
// colors directly with the Fill Style commands. If the RGB color is not > v2.A0
// permissable, the closest match from the Color Map table will be       > v2.A0
// located and used.  The number of bits of precision used in the        > v2.A0
// encoded RGB value will be determined by the RIP_SET_COLOR_MODE        > v2.A0
// command.                                                              > v2.A0
type FillStyle struct {
	Pattern int `ripscrip:"2"`
	Color   int `ripscrip:"2"`
}

type FillPattern struct {
	Pattern [8]uint8 `ripscrip:"2"`
	Color   int      `ripscrip:"2"`
}

type Fill struct {
	X, Y   int `ripscrip:"2"`
	Border int `ripscrip:"2"`
}

type LineStyle struct {
	// Style   int `ripscrip:"2"`
	OffDraw int `ripscrip:"1"`
	Style   int `ripscrip:"1"`
	UserPat int `ripscrip:"4"`
	Thick   int `ripscrip:"2"`
}

type GetImage struct {
	X0, Y0 int `ripscrip:"2"`
	X1, Y1 int `ripscrip:"2"`
	Res    int `ripscrip:"1"`
}

// LoadIcon reads an icon from the caller's icon FS and stamps it on screen. The
// modes are RIP_PUT_IMAGE's; Clipboard 1 also captures it to the clipboard.
type LoadIcon struct {
	X, Y      int       `ripscrip:"2"`
	Mode      WriteMode `ripscrip:"2"`
	Clipboard int       `ripscrip:"1"`
	Res       int       `ripscrip:"2"`
	Filename  string    `ripscrip:"-1"`
}

// WriteIcon saves the clipboard to a file on the terminal's disk. Parsed and
// ignored: a renderer has no business writing to the caller's filesystem.
type WriteIcon struct {
	Res      int    `ripscrip:"1"`
	Filename string `ripscrip:"-1"`
}

// CopyRegion scrolls a region of the text window. Parsed and ignored, like the
// rest of the text window commands.
type CopyRegion struct {
	X0, Y0   int `ripscrip:"2"`
	X1, Y1   int `ripscrip:"2"`
	Res      int `ripscrip:"2"`
	DestLine int `ripscrip:"2"`
}

// GotoXY moves the text cursor. Parsed and ignored: this renderer has no text
// window, so there is no cursor to move.
type GotoXY struct {
	X, Y int `ripscrip:"2"`
}

// Home moves the text cursor to the top left of the text window.
type Home struct{}

// EraseEOL clears the text window line from the cursor to the end of the line.
type EraseEOL struct{}

// Define declares a text variable. Parsed and ignored; RIP_TEXT_VARIABLE
// substitution is not implemented either.
type Define struct {
	Flags int    `ripscrip:"3"`
	Res   int    `ripscrip:"2"`
	Text  string `ripscrip:"-1"`
}

// FileQuery asks the terminal whether a file exists. It only makes sense in a
// live session with a host to answer to, so it is parsed and ignored.
type FileQuery struct {
	Mode     int    `ripscrip:"2"`
	Res      int    `ripscrip:"4"`
	Filename string `ripscrip:"-1"`
}

// ReadScene plays back another RIP file from the terminal's disk. Parsed and
// ignored: nothing resolves the name, and a scene that could include arbitrary
// files is not something to implement on the strength of the spec alone.
type ReadScene struct {
	Res      int    `ripscrip:"8"`
	Filename string `ripscrip:"-1"`
}

type PutImage struct {
	X, Y int       `ripscrip:"2"`
	Mode WriteMode `ripscrip:"2"`
	Res  int       `ripscrip:"1"`
}

type FontStyle struct {
	Font      int           `ripscrip:"2"`
	Direction TextDirection `ripscrip:"2"`
	Size      int           `ripscrip:"2"`
	Res       int           `ripscrip:"2"`
}

type TextXY struct {
	X, Y int    `ripscrip:"2"`
	Text string `ripscrip:"-1"`
}

type Text struct {
	Text string `ripscrip:"-1"`
}

type BeginText struct {
	X1, Y1, X2, Y2 int `ripscrip:"2"`
	Reserved       int `ripscrip:"2"`
}

type EndText struct{}

type RegionText struct {
	Justify int    `ripscrip:"1"` // 0 = Don't right/left justify.  Left-justify only, 1 = Perform right/left margin justification of this line of text.
	Text    string `ripscrip:"-1"`
}

type ButtonStyle struct {
	Width, Height        int `ripscrip:"2"`
	Orientation          int `ripscrip:"2"`
	Flags                int `ripscrip:"4"`
	Size                 int `ripscrip:"2"`
	DropshadowForeground int `ripscrip:"2"`
	DropshadowBackground int `ripscrip:"2"`
	Bright               int `ripscrip:"2"`
	Dark                 int `ripscrip:"2"`
	Surface              int `ripscrip:"2"`
	GrpNo                int `ripscrip:"2"`
	Flags2               int `ripscrip:"2"`
	ULineCol             int `ripscrip:"2"`
	CornerCol            int `ripscrip:"2"`
	Res                  int `ripscrip:"6"`
}

type Button struct {
	X0, Y0 int    `ripscrip:"2"`
	X1, Y1 int    `ripscrip:"2"`
	Hotkey int    `ripscrip:"2"`
	Flags  int    `ripscrip:"1"`
	Res    int    `ripscrip:"1"`
	Text   string `ripscrip:"-1"`
}

type NoMore struct{}

// UnknownCommand is a command the parser recognized the shape of but has no entry
// for: a level, a command character, and the raw text up to the next command.
//
// The renderer logs and ignores it. It exists so that skipping is visible to a
// caller reading commands itself, rather than silently absent, and so that
// Command's contract stays "a command or an error". Its arguments are not decoded
// — nothing knows their widths — so Raw is the only record of them, and Writer
// deliberately refuses to re-emit one.
type UnknownCommand struct {
	Level int
	Cmd   byte
	Raw   string
}

type Query struct {
	Mode      int    `ripscrip:"1"`
	WindowNum int    `ripscrip:"1"`
	Reserved  int    `ripscrip:"2"`
	QueryText string `ripscrip:"-1"`
}

var commandTypes = make(map[reflect.Type]commandKey)

func init() {
	for k, c := range commands {
		commandTypes[reflect.TypeOf(c.st).Elem()] = k
	}
}

var commands = map[commandKey]*commandInfo{
	{level: 0, cmd: '*'}: {
		name:     "RIP_RESET_WINDOWS",
		function: "Clear Graphics/Text Windows & reset to full screen",
		st:       &ResetWindows{},
	},
	{level: 0, cmd: 'a'}: {
		name:          "RIP_ONE_PALETTE",
		function:      "Set color of 16-color Palette from Master Palette",
		usesDrawColor: true,
		st:            &OnePalette{},
	},
	{level: 0, cmd: 'c'}: {
		name:          "RIP_COLOR",
		function:      "Set current Drawing Color for graphics",
		usesDrawColor: true,
		st:            &Color{},
	},
	{level: 0, cmd: 'e'}: {
		name:     "RIP_ERASE_WINDOW",
		function: "Clears Text Window to current background color",
		st:       &EraseWindow{},
	},
	{level: 0, cmd: 'g'}: {
		name:     "RIP_GOTOXY",
		function: "Move text cursor to row & column in Text Window",
		st:       &GotoXY{},
	},
	{level: 0, cmd: 'i'}: {
		name:            "RIP_OVAL_PIE_SLICE",
		function:        "Draws an elliptical pie slice",
		usesDrawColor:   true,
		usesLineThick:   true,
		usesFillColor:   true,
		usesFillPattern: true,
		usesViewport:    true,
		st:              &OvalPieSlice{},
	},
	{level: 0, cmd: 'l'}: {
		name:     "RIP_POLYLINE",
		function: "Draw a Poly-Line (multi-faceted line)",
		// Uses Back Color: YES                                                  > v2.A1
		// Uses Line Style: YES                                                  > v2.A2
		// Uses Fill Style: NO                                                   > v2.A2
		// Uses Font Style: NO                                                   > v1.54
		// Uses Port: YES                                                  > v2.A3
		// Uses Base Math: Current setting                                      > v2.A2
		usesDrawColor:   true,
		usesLinePattern: true,
		usesLineThick:   true,
		usesWriteMode:   true,
		usesViewport:    true,
		st:              &PolyLine{},
	},
	{level: 0, cmd: 'm'}: {
		name:         "RIP_MOVE",
		function:     "Move the current drawing position to (X,Y)",
		usesViewport: true,
		st:           &Move{},
	},
	{level: 0, cmd: 'o'}: {
		name:     "RIP_FILLED_OVAL",
		function: "Draw filled ellipse using current color/pattern",
		// usesBackColor: true,
		// usesLineStyle: true,
		// usesFillStyle: true,
		// usesPort: true,
		// usesBaseMath: BaseMathCurrentSetting,
		usesDrawColor:   true,
		usesLineThick:   true,
		usesFillColor:   true,
		usesFillPattern: true,
		usesViewport:    true,
		st:              &FilledOval{},
	},
	{level: 0, cmd: 'p'}: {
		name:     "RIP_FILLED_POLYGON",
		function: "Draw filled polygon in current color/fill pattern",
		// Uses Back Color: YES                                                  > v2.A1
		// Uses Line Style: YES                                                  > v2.A2
		// Uses Fill Style: YES                                                  > v2.A2
		// Uses Font Style: NO
		// Uses Port: YES                                                  > v2.A3
		usesDrawColor:   true,
		usesLinePattern: true,
		usesLineThick:   true,
		usesFillColor:   true,
		usesFillPattern: true,
		usesWriteMode:   true,
		usesViewport:    true,
		st:              &FilledPolygon{},
	},
	{level: 0, cmd: 's'}: {
		name:            "RIP_FILL_PATTERN",
		function:        "Set user-definable (custom) fill pattern/color",
		usesFillColor:   true,
		usesFillPattern: true,
		st:              &FillPattern{},
	},
	{level: 0, cmd: 'v'}: {
		name:     "RIP_VIEWPORT",
		function: "Define the size & location of the Graphics Window",
		st:       &Viewport{},
	},
	{level: 0, cmd: 'w'}: {
		name:     "RIP_TEXT_WINDOW",
		function: "Define the size and location of the Text Window",
		st:       &TextWindow{},
	},
	{level: 0, cmd: 'A'}: {
		name:          "RIP_ARC",
		function:      "Draw circular arc in current color/line thickness",
		usesDrawColor: true,
		usesLineThick: true,
		usesViewport:  true,
		st:            &Arc{},
	},
	{level: 0, cmd: 'B'}: {
		name:            "RIP_BAR",
		function:        "Draw filled rectangle with fill color/pattern",
		usesFillColor:   true,
		usesFillPattern: true,
		usesViewport:    true,
		st:              &Bar{},
	},
	{level: 0, cmd: 'C'}: {
		name:          "RIP_CIRCLE",
		function:      "Draw circle in current color and line thickness",
		usesDrawColor: true,
		usesLineThick: true,
		usesViewport:  true,
		st:            &Circle{},
	},
	{level: 0, cmd: 'E'}: {
		name:     "RIP_ERASE_VIEW",
		function: "Clear Graphics Window to current background color",
		st:       &EraseView{},
	},
	{level: 0, cmd: 'F'}: {
		name:            "RIP_FILL",
		function:        "Flood fill screen area with current fill settings",
		usesFillColor:   true,
		usesFillPattern: true,
		usesViewport:    true,
		st:              &Fill{},
	},
	{level: 0, cmd: 'H'}: {
		name:     "RIP_HOME",
		function: "Move cursor to upper-left corner of Text Window",
		st:       &Home{},
	},
	{level: 0, cmd: 'I'}: {
		name:            "RIP_PIE_SLICE",
		function:        "Draws a circular pie slice",
		usesDrawColor:   true,
		usesLineThick:   true,
		usesFillColor:   true,
		usesFillPattern: true,
		usesViewport:    true,
		st:              &PieSlice{},
	},
	{level: 0, cmd: 'L'}: {
		name:            "RIP_LINE",
		function:        "Draw a line in the current color/line style",
		usesDrawColor:   true,
		usesLinePattern: true,
		usesLineThick:   true,
		usesWriteMode:   true,
		usesViewport:    true,
		st:              &Line{},
	},
	{level: 0, cmd: 'O'}: {
		name:     "RIP_OVAL",
		function: "Draw elliptical arc in current color/line style",
		// usesBackColor: true,
		// usesLineStyle: false,
		// usesFillStyle: false,
		// usesPort: true,
		// usesBaseMath: BaseMathCurrentSetting,
		usesDrawColor: true,
		usesLineThick: true,
		usesViewport:  true,
		st:            &Oval{},
	},
	{level: 0, cmd: 'P'}: {
		name:            "RIP_POLYGON",
		function:        "Draw polygon in current color/line-style",
		usesDrawColor:   true,
		usesLinePattern: true,
		usesLineThick:   true,
		usesWriteMode:   true,
		usesViewport:    true,
		st:              &Polygon{},
	},
	{level: 0, cmd: 'Q'}: {
		name:          "RIP_SET_PALETTE",
		function:      "Set 16-color Palette from master 64-color palette",
		usesDrawColor: true,
		st:            &SetPalette{},
	},
	{level: 0, cmd: 'R'}: {
		name:            "RIP_RECTANGLE",
		function:        "Draw a rectangle in current color/line style",
		usesDrawColor:   true,
		usesLinePattern: true,
		usesLineThick:   true,
		usesWriteMode:   true,
		usesViewport:    true,
		st:              &Rectangle{},
	},
	{level: 0, cmd: 'S'}: {
		name:     "RIP_FILL_STYLE",
		function: "Set current fill style (predefined) & fill color",
		// Uses Back Color: NO                                                   > v2.A1
		// Uses Line Style: NO                                                   > v2.A2
		// Uses Fill Style: YES                                                  > v2.A2
		// Uses Font Style: NO
		// Uses Port: NO                                                   > v2.A3
		// Uses Base Math: Current setting                                      > v2.A2
		usesFillColor:   true,
		usesFillPattern: true,
		st:              &FillStyle{},
	},
	{level: 0, cmd: 'T'}: {
		name:          "RIP_TEXT",
		function:      "Draw text in current font/color at current spot",
		usesDrawColor: true,
		usesWriteMode: true,
		usesFontSizes: true,
		usesViewport:  true,
		st:            &Text{},
	},
	{level: 0, cmd: 'V'}: {
		name:     "RIP_OVAL_ARC",
		function: "Draw an elliptical arc",
		// Uses Back Color: YES                                                  > v2.A1
		// Uses Line Style: YES                                                  > v2.A2
		// Uses Fill Style: NO                                                   > v2.A2
		// Uses Font Style: NO
		// Uses Port: YES                                                  > v2.A3
		// Uses Base Math: Current setting                                      > v2.A2
		usesDrawColor: true,
		usesLineThick: true,
		usesViewport:  true,
		st:            &OvalArc{},
	},
	{level: 0, cmd: 'W'}: {
		name:          "RIP_WRITE_MODE",
		function:      "Set drawing mode for graphics primitives",
		usesWriteMode: true,
		st:            &SetWriteMode{},
	},
	{level: 0, cmd: 'X'}: {
		name:          "RIP_PIXEL",
		function:      "Draws a one pixel using current drawing color",
		usesDrawColor: true,
		usesViewport:  true,
		st:            &Pixel{},
	},
	{level: 0, cmd: 'Y'}: {
		name:          "RIP_FONT_STYLE",
		function:      "Select current font style, orientation and size",
		usesFontSizes: true,
		st:            &FontStyle{},
	},
	{level: 0, cmd: 'Z'}: {
		name:            "RIP_BEZIER",
		function:        "Draw a bezier curve",
		usesDrawColor:   true,
		usesLinePattern: true,
		usesLineThick:   true,
		usesWriteMode:   true,
		usesViewport:    true,
		st:              &Bezier{},
	},
	{level: 0, cmd: '='}: {
		name:            "RIP_LINE_STYLE",
		function:        "Defines a line style and thickness",
		usesLinePattern: true,
		usesLineThick:   true,
		st:              &LineStyle{},
	},
	{level: 0, cmd: '@'}: {
		name:          "RIP_TEXT_XY",
		function:      "Draw text in current font/color at specific spot",
		usesDrawColor: true,
		usesWriteMode: true,
		usesFontSizes: true,
		usesViewport:  true,
		st:            &TextXY{},
	},
	{level: 0, cmd: '>'}: {
		name:     "RIP_ERASE_EOL",
		function: "Erase current line from cursor to end of line",
		st:       &EraseEOL{},
	},
	{level: 0, cmd: '#'}: {
		name:     "RIP_NO_MORE",
		function: "End of RIPscrip Scene",
		st:       &NoMore{},
	},

	// Level 1

	{level: 1, cmd: '\x1b'}: {
		name:     "RIP_QUERY",
		function: "Query the contents of a text variable",
		st:       &Query{},
	},
	{level: 1, cmd: 't'}: {
		name:          "RIP_REGION_TEXT",
		function:      "Display a line of text in rectangular text region",
		usesDrawColor: true,
		usesWriteMode: true,
		usesFontSizes: true,
		usesViewport:  true,
		st:            &RegionText{},
	},
	{level: 1, cmd: 'B'}: {
		name:     "RIP_BUTTON_STYLE",
		function: "Button style definition",
		st:       &ButtonStyle{},
	},
	{level: 1, cmd: 'C'}: {
		name:         "RIP_GET_IMAGE",
		function:     "Copy rectangular image to clipboard (as icon)",
		usesViewport: true,
		st:           &GetImage{},
	},
	{level: 1, cmd: 'D'}: {
		name:     "RIP_DEFINE",
		function: "Define a text variable",
		st:       &Define{},
	},
	{level: 1, cmd: 'E'}: {
		name:         "RIP_END_TEXT",
		function:     "End a rectangular text region",
		usesViewport: true,
		st:           &EndText{},
	},
	{level: 1, cmd: 'F'}: {
		name:     "RIP_FILE_QUERY",
		function: "Query existing information on a particular file",
		st:       &FileQuery{},
	},
	{level: 1, cmd: 'G'}: {
		name:     "RIP_COPY_REGION",
		function: "Copy screen region up/down",
		st:       &CopyRegion{},
	},
	{level: 1, cmd: 'I'}: {
		name:         "RIP_LOAD_ICON",
		function:     "Loads and displays a disk-based icon to screen",
		usesViewport: true,
		st:           &LoadIcon{},
	},
	{level: 1, cmd: 'K'}: {
		name:     "RIP_KILL_MOUSE_FIELDS",
		function: "Destroys all previously defined hot mouse regions",
		st:       &KillMouseFields{},
	},
	{level: 1, cmd: 'M'}: {
		name:         "RIP_MOUSE",
		function:     "Defines a rectangular hot mouse region",
		usesViewport: true,
		st:           &Mouse{},
	},
	{level: 1, cmd: 'P'}: {
		name:         "RIP_PUT_IMAGE",
		function:     "Pastes the clipboard contents onto the screen",
		usesViewport: true,
		st:           &PutImage{},
	},
	{level: 1, cmd: 'R'}: {
		name:            "RIP_READ_SCENE",
		function:        "Playback local .RIP file",
		usesDrawColor:   true,
		usesLinePattern: true,
		usesLineThick:   true,
		usesFillColor:   true,
		usesFillPattern: true,
		usesWriteMode:   true,
		usesFontSizes:   true,
		st:              &ReadScene{},
	},
	{level: 1, cmd: 'T'}: {
		name:         "RIP_BEGIN_TEXT",
		function:     "Define a rectangular text region",
		usesViewport: true,
		st:           &BeginText{},
	},
	{level: 1, cmd: 'U'}: {
		name:          "RIP_BUTTON",
		function:      "Define a Mouse Button",
		usesFontSizes: true,
		usesViewport:  true,
		st:            &Button{},
	},
	{level: 1, cmd: 'W'}: {
		name:     "RIP_WRITE_ICON",
		function: "Write contents of the clipboard (icon) to disk",
		st:       &WriteIcon{},
	},
}

type structFieldInfo struct {
	name  string
	index int
	size  int
	// countFieldIndex int
}

type structInfo struct {
	fields []structFieldInfo
}

const tagName = "ripscrip"

var (
	structTypeCacheMu sync.RWMutex
	structTypeCache   = make(map[reflect.Type]*structInfo)
)

func infoForStruct(structType reflect.Type) *structInfo {
	structTypeCacheMu.RLock()
	sm := structTypeCache[structType]
	structTypeCacheMu.RUnlock()
	if sm != nil {
		return sm
	}

	structTypeCacheMu.Lock()
	defer structTypeCacheMu.Unlock()

	// Check again in case someone beat us
	sm = structTypeCache[structType]
	if sm != nil {
		return sm
	}

	sm = &structInfo{}
	for i := 0; i < structType.NumField(); i++ {
		field := structType.Field(i)
		if field.PkgPath != "" && !field.Anonymous {
			continue
		}
		tagValue := field.Tag.Get(tagName)
		if tagValue == "" {
			// No tag, so the field isn't part of the wire format. Commands like
			// RawText and TextVariable are handled specially by the parser and
			// writer rather than field by field.
			//
			// strings.Split("", ",") returns [""], not an empty slice, so a
			// length check here would never fire.
			continue
		}
		tagOptions := strings.Split(tagValue, ",")
		size, err := strconv.Atoi(tagOptions[0])
		if err != nil {
			panic(fmt.Sprintf("invalid size in ripscrip tag %q on %s.%s", tagOptions[0], structType.Name(), field.Name))
		}
		sm.fields = append(sm.fields, structFieldInfo{
			name:  field.Name,
			index: i,
			size:  size,
		})
	}
	structTypeCache[structType] = sm
	return sm
}
