package ripscrip

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strconv"
	"strings"
)

type SyntaxError struct {
	Row int
	Err error
}

func (e SyntaxError) Error() string {
	return fmt.Sprintf("ripscrip: syntax error at row %d: %s", e.Row, e.Err)
}

func (e SyntaxError) Unwrap() error {
	return e.Err
}

// Parser reads commands from a RIPscrip file. It reads no further ahead than the
// current line, so the input can be a live connection.
type Parser struct {
	scn *bufio.Scanner
	// line is what is left of the current command line. It is empty or starts at
	// a command.
	line string
	// pending are results that come before the rest of line.
	pending []parsed
	// isSauce is set by split when the token it returned is a SAUCE record.
	isSauce bool
	row     int
	// Positions in the input: how far it has been scanned, where the last token
	// starts, and where the text of the current line ends.
	offset, tokenStart, lineEnd int
}

type parsed struct {
	cmd Command
	err error
}

// maxLineSize bounds a single logical line. bufio.Scanner defaults to 64 KiB,
// which a long run of continued lines can exceed.
const maxLineSize = 1 << 20

// textVariableRE matches the name in a $NAME$ text variable.
var textVariableRE = regexp.MustCompile(`^[A-Z]+$`)

func NewParser(r io.Reader) *Parser {
	p := &Parser{scn: bufio.NewScanner(r)}
	p.scn.Buffer(nil, maxLineSize)
	p.scn.Split(p.split)
	return p
}

// split is a bufio.SplitFunc that returns lines, and a SAUCE record as a token of
// its own. A record is binary, so it can contain a newline, and it doesn't have to
// start on a new line.
func (p *Parser) split(data []byte, atEOF bool) (advance int, token []byte, err error) {
	defer func() {
		p.tokenStart = p.offset
		p.offset += advance
	}()
	p.isSauce = false
	start, record, more := findSauce(data, atEOF)
	switch {
	case more:
		return 0, nil, nil
	case start == 0:
		p.isSauce = true
		return record + sauceSize, data[record : record+sauceSize], nil
	case start > 0:
		return start, data[:start], nil
	}
	return bufio.ScanLines(data, atEOF)
}

// Next reports whether there is another command to read. When it returns false,
// Err tells a read error from the end of the input.
func (p *Parser) Next() bool {
	for {
		if len(p.pending) != 0 {
			return true
		}
		// Skip empty commands, as in "!|" and "!|c0F||L...".
		for p.line == "|" || strings.HasPrefix(p.line, "||") {
			p.line = p.line[1:]
		}
		if p.line != "" {
			return true
		}
		if !p.scn.Scan() {
			return false
		}
		p.readLine()
	}
}

// Err returns the error that ended the input, or nil at the end of it.
func (p *Parser) Err() error {
	return p.scn.Err()
}

// Offset returns how many bytes of the input the commands returned so far take up.
// It counts a few bytes too many until the end of a command line that is continued
// over several lines.
func (p *Parser) Offset() int {
	return p.lineEnd - len(p.line)
}

// Command returns the next command. Call it once after each call to Next that
// returned true.
//
// A command that can't be decoded is a SyntaxError. The parser is then positioned
// at the command after it, so the caller may continue.
func (p *Parser) Command() (Command, error) {
	if !p.Next() {
		if err := p.Err(); err != nil {
			return nil, err
		}
		return nil, io.EOF
	}
	if len(p.pending) != 0 {
		res := p.pending[0]
		p.pending = p.pending[1:]
		return res.cmd, res.err
	}
	cmd, n, err := decodeCommand(p.line)
	if err != nil {
		p.line = p.line[endOfCommand(p.line, 1):]
		return nil, SyntaxError{Row: p.row, Err: err}
	}
	p.line = p.line[n:]
	return cmd, nil
}

// readLine splits the line that was just scanned into pending and line.
func (p *Parser) readLine() {
	p.row++
	if p.isSauce {
		p.lineEnd = p.offset
		p.pending = append(p.pending, parsed{cmd: parseSauce(p.scn.Text())})
		return
	}
	text := strings.TrimRight(p.scn.Text(), "\r\n")
	p.lineEnd = p.tokenStart + len(text)
	start := commandStart(text)
	if start != 0 {
		raw := text
		if start > 0 {
			raw = text[:start]
		}
		p.pending = append(p.pending, parsed{cmd: &RawText{Text: raw}})
	}
	if start < 0 {
		return
	}
	line := text[start+1:]

	// Only an unescaped trailing backslash continues the line. A run of trailing
	// backslashes pairs up into literal ones, so the line continues only when the
	// run has odd length. The leftover escaped pairs are unescaped later, when the
	// text field itself is decoded.
	//
	// From rule 13 of the spec, this draws "a literal \used in the message":
	//
	//	!|@2233this is a text line with a literal \\\
	//	used in the message
	for trailingBackslashes(line)%2 == 1 {
		line = line[:len(line)-1]
		p.row++
		more := p.scn.Scan()
		if !more || p.isSauce {
			err := fmt.Errorf("truncate continued line: %w", io.ErrUnexpectedEOF)
			p.pending = append(p.pending, parsed{err: SyntaxError{Row: p.row, Err: err}})
			if more {
				p.pending = append(p.pending, parsed{cmd: parseSauce(p.scn.Text())})
			}
			return
		}
		text := strings.TrimRight(p.scn.Text(), "\r\n")
		p.lineEnd = p.tokenStart + len(text)
		line += text
	}
	p.line = line
}

// commandStart returns the index in a line of the character that starts a command
// sequence, or -1 if the whole line is raw text.
//
// "!" only starts one at the beginning of a line, so that users of a BBS can't
// insert commands in a message. Ctrl-A and Ctrl-B, which they couldn't type, start
// one anywhere (rule 12 of the spec).
func commandStart(line string) int {
	if strings.HasPrefix(line, "!|") {
		return 0
	}
	for i := range len(line) - 1 {
		if (line[i] == 0x01 || line[i] == 0x02) && line[i+1] == '|' {
			return i
		}
	}
	return -1
}

// endOfCommand returns the index in s of the '|' that starts the next command,
// searching from start, or len(s) if this is the last command on the line.
//
// Only an unescaped '|' separates commands: a text argument holds a literal one
// as "\|", the same escape decodeValue unescapes. Scanning for a raw '|' would
// end the skip in the middle of a command whose text contains one.
func endOfCommand(s string, start int) int {
	for i := start; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++ // skip whatever it escapes, including another backslash
		case '|':
			return i
		}
	}
	return len(s)
}

// trailingBackslashes returns the length of the run of backslashes at the end of s.
func trailingBackslashes(s string) int {
	n := 0
	for n < len(s) && s[len(s)-1-n] == '\\' {
		n++
	}
	return n
}

func decodeCommand(line string) (Command, int, error) {
	origLine := line
	if line == "" {
		return nil, 0, fmt.Errorf("empty command: %w", io.ErrUnexpectedEOF)
	}
	if line[0] != '|' {
		ix := strings.IndexByte(line, '|')
		if ix < 0 {
			ix = len(line)
		}
		return &RawText{Text: line[:ix]}, ix, nil
	}
	line = line[1:]
	// Special case "W0" since it doesn't fit spec (should have a MegaNum of length 2).
	// This shows up in RIPscripts in the wild.
	if line == "W0" || strings.HasPrefix(line, "W0|") {
		return &SetWriteMode{Mode: WriteModeNormal}, 3, nil
	}
	ix := 0
	for ; ix < 9; ix++ {
		if len(line) <= ix || (line[ix] < '0' || line[ix] > '9') {
			break
		}
	}
	var cmdLevel int
	if ix > 0 {
		var err error
		cmdLevel, err = strconv.Atoi(line[:ix])
		if err != nil {
			return nil, 0, fmt.Errorf("invalid command level number %q", line[:ix])
		}
	}
	if ix >= len(line) || line[ix] == '|' {
		return nil, 0, fmt.Errorf("missing command type: %w", io.ErrUnexpectedEOF)
	}
	cmdType := line[ix]
	if cmdType == '$' {
		ix2 := strings.IndexByte(line[ix+1:], '$')
		if ix2 > 0 {
			textVar := line[ix+1 : ix+1+ix2]
			if textVariableRE.MatchString(textVar) {
				return &TextVariable{Name: textVar}, 3 + len(textVar), nil
			}
		}
	}
	cmd := commands[commandKey{level: cmdLevel, cmd: cmdType}]
	if cmd == nil {
		// An unknown command is reported, not fatal. Its arguments can't be
		// decoded without knowing their widths, so skip to the start of the next
		// command on the line. RIPscrip 2.0 adds commands this package doesn't
		// implement, and a terminal handed one from a later revision skips it
		// rather than abandoning the scene; PabloDraw does the same.
		end := endOfCommand(line, ix+1)
		return &UnknownCommand{Level: cmdLevel, Cmd: cmdType, Raw: line[:end]}, end + 1, nil
	}
	if cmd.st == nil {
		return nil, ix, fmt.Errorf("command %s missing type struct", cmd.name)
	}

	line = line[ix+1:]
	st, n, err := decodeStruct(reflect.ValueOf(cmd.st), line)
	if err != nil {
		return nil, n, err
	}
	line = line[n:]
	c, ok := st.(Command)
	if !ok {
		return nil, n, fmt.Errorf("command %s type struct %T is not a Command", cmd.name, st)
	}
	return c, len(origLine) - len(line), nil
}

func decodeStruct(stValue reflect.Value, line string) (stif any, n int, err error) {
	origLine := line
	stType := stValue.Type()
	if stType.Kind() == reflect.Pointer {
		stType = stValue.Elem().Type()
	}
	st := reflect.New(stType)
	stInfo := infoForStruct(stType)
	ste := st.Elem()
	for _, fi := range stInfo.fields {
		field := ste.Field(fi.index)
		n, err := decodeValue(field, fi.size, line)
		if err != nil {
			return nil, len(origLine) - len(line), fmt.Errorf("field %s decode failed: %w", fi.name, err)
		}
		line = line[n:]
	}

	return st.Interface(), len(origLine) - len(line), nil
}

// decodeMegaNumPrefix decodes the first size characters of line as a MegaNum. It
// returns io.ErrUnexpectedEOF (wrapped) if the line is too short.
func decodeMegaNumPrefix(line string, size int) (int, error) {
	if len(line) < size {
		return 0, fmt.Errorf("need %d characters for MegaNum, have %d: %w", size, len(line), io.ErrUnexpectedEOF)
	}
	v, err := decodeMegaNum(line[:size])
	if err != nil {
		return 0, fmt.Errorf("invalid MegaNum %q: %w", line[:size], err)
	}
	return v, nil
}

func decodeValue(field reflect.Value, size int, line string) (int, error) {
	origLine := line
	switch field.Kind() {
	case reflect.String:
		// Scan to the unescaped '|' that ends the field, unescaping as we go so
		// an escaped separator is neither a terminator nor left in the result.
		var sb strings.Builder
		ix := 0
		for ix < len(line) {
			c := line[ix]
			if c == '|' {
				break
			}
			if c == '\\' && ix+1 < len(line) {
				if n := line[ix+1]; n == '!' || n == '|' || n == '\\' {
					sb.WriteByte(n)
					ix += 2
					continue
				}
			}
			sb.WriteByte(c)
			ix++
		}
		field.SetString(sb.String())
		line = line[ix:]
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if size <= 0 {
			return 0, errors.New("missing valid MegaNum size >= 0")
		}
		v, err := decodeMegaNumPrefix(line, size)
		if err != nil {
			return 0, err
		}
		field.SetInt(int64(v))
		line = line[size:]
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if size <= 0 {
			return 0, errors.New("missing valid MegaNum size >= 0")
		}
		v, err := decodeMegaNumPrefix(line, size)
		if err != nil {
			return 0, err
		}
		field.SetUint(uint64(v))
		line = line[size:]
	case reflect.Array:
		n := field.Len()

		// TODO: support arrays of things other than ints
		if size <= 0 {
			return 0, errors.New("missing valid MegaNum size >= 0")
		}
		for i := range n {
			v, err := decodeMegaNumPrefix(line, size)
			if err != nil {
				return 0, err
			}
			f := field.Index(i)
			switch f.Kind() {
			case reflect.Uint8:
				f.SetUint(uint64(v))
			default:
				field.Index(i).SetInt(int64(v))
			}
			line = line[size:]
		}
	case reflect.Slice:
		n, err := decodeMegaNumPrefix(line, 2)
		if err != nil {
			return 0, err
		}
		line = line[2:]
		sl := reflect.MakeSlice(field.Type(), n, n)
		field.Set(sl)
		for i := range n {
			n, err := decodeValue(field.Index(i), size, line)
			if err != nil {
				return len(origLine) - len(line), err
			}
			line = line[n:]
		}
	case reflect.Struct:
		v, n, err := decodeStruct(field, line)
		if err != nil {
			return 0, err
		}
		if field.Kind() == reflect.Pointer {
			field.Set(reflect.ValueOf(v))
		} else {
			field.Set(reflect.ValueOf(v).Elem())
		}
		line = line[n:]
	default:
		return 0, fmt.Errorf("invalid command argument field type %s", field.Kind())
	}
	return len(origLine) - len(line), nil
}
