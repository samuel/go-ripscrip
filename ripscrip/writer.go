package ripscrip

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
)

type Writer struct {
	w       io.Writer
	lineLen int
}

func NewWriter(w io.Writer) *Writer {
	return &Writer{
		w: w,
	}
}

// func (w *Writer) Flush() error {
//	if len(w.b) != 0 {
//		if !strings.HasPrefix(line, "!|") {
//			return &RawText{Text: line}, nil
//		}
//	}
//	return nil
// }

// !|1K|*|W00|c0F|=00000001|R281JF87S|#|#|#

// // KillMouseFields destroys all previously defined hot mouse regions.
// //
// // This command will "forget" all Mouse Regions.  Use it at the beginning
// // of each Scene, so that one scene's Mouse Regions don't get used in
// // another.
// func (w *Writer) KillMouseFields() error {
//	return w.command("1K")
// }
//
// func (w *Writer) Line(x1, y1, x2, y2 int) error {
//
// }

func (w *Writer) Command(cmd Command) error {
	val := reflect.ValueOf(cmd)
	if val.Kind() == reflect.Pointer {
		val = val.Elem()
	}

	// Two commands aren't `!|` commands at all and can't go through the table.
	switch c := cmd.(type) {
	case *RawText:
		return w.rawText(c.Text)
	case RawText:
		return w.rawText(c.Text)
	case *TextVariable:
		return w.command("$" + c.Name + "$")
	case TextVariable:
		return w.command("$" + c.Name + "$")
	}

	cmdTyp := val.Type()
	cmdKey, ok := commandTypes[cmdTyp]
	if !ok {
		return fmt.Errorf("ripscrip: %s is not a writable command", cmdTyp)
	}

	var cmdStr string
	if cmdKey.level == 0 {
		cmdStr = string(rune(cmdKey.cmd))
	} else {
		cmdStr = fmt.Sprintf("%d%c", cmdKey.level, cmdKey.cmd)
	}

	args, err := encodeStruct(val)
	if err != nil {
		return fmt.Errorf("ripscrip: encoding %s: %w", cmdTyp, err)
	}
	return w.command(cmdStr + args)
}

// encodeStruct encodes every tagged field of a struct, the inverse of decodeStruct.
func encodeStruct(val reflect.Value) (string, error) {
	var sb strings.Builder
	for _, f := range infoForStruct(val.Type()).fields {
		s, err := encodeValue(val.Field(f.index), f.size)
		if err != nil {
			return "", fmt.Errorf("field %s: %w", f.name, err)
		}
		sb.WriteString(s)
	}
	return sb.String(), nil
}

// encodeValue is the inverse of decodeValue and accepts the same kinds.
func encodeValue(field reflect.Value, size int) (string, error) {
	switch field.Kind() {
	case reflect.String:
		return escapeText(field.String()), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if size <= 0 {
			return "", errors.New("missing valid MegaNum size >= 0")
		}
		return encodeMegaNum(int(field.Int()), size)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if size <= 0 {
			return "", errors.New("missing valid MegaNum size >= 0")
		}
		return encodeMegaNum(int(field.Uint()), size)
	case reflect.Array:
		var sb strings.Builder
		for i := range field.Len() {
			s, err := encodeValue(field.Index(i), size)
			if err != nil {
				return "", err
			}
			sb.WriteString(s)
		}
		return sb.String(), nil
	case reflect.Slice:
		// A two digit count, then the elements, matching decodeValue.
		n, err := encodeMegaNum(field.Len(), 2)
		if err != nil {
			return "", fmt.Errorf("%d elements is too many: %w", field.Len(), err)
		}
		var sb strings.Builder
		sb.WriteString(n)
		for i := range field.Len() {
			s, err := encodeValue(field.Index(i), size)
			if err != nil {
				return "", err
			}
			sb.WriteString(s)
		}
		return sb.String(), nil
	case reflect.Struct:
		return encodeStruct(field)
	default:
		return "", fmt.Errorf("invalid command argument field type %s", field.Kind())
	}
}

// escapeText escapes the characters that decodeValue unescapes, so a text field
// round trips. Without this a `|` in the text ends the field when read back, and
// a trailing `\` reads as a line continuation.
func escapeText(s string) string {
	if !strings.ContainsAny(s, `\|!`) {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s) + 8)
	for i := range len(s) {
		switch c := s[i]; c {
		case '\\', '|', '!':
			sb.WriteByte('\\')
			sb.WriteByte(c)
		default:
			sb.WriteByte(c)
		}
	}
	return sb.String()
}

// maxLineLen is the longest line the writer emits, including the leading "!" and
// any trailing "\" continuation.
const maxLineLen = 80

// command writes one command, starting a new line if it doesn't fit. A command
// too long for a line of its own is split across continuation lines.
func (w *Writer) command(s string) error {
	// The write below is "|" + s, and starting a line costs another byte for the
	// "!" — both have to be counted or the line overruns.
	need := len(s) + 1
	if w.lineLen == 0 {
		need++
	}
	if w.lineLen != 0 && w.lineLen+need > maxLineLen {
		if err := w.newline(); err != nil {
			return err
		}
	}
	if err := w.startLine(); err != nil {
		return err
	}
	return w.write("|" + s)
}

// rawText writes a line of text that isn't a command. Such a line must not start
// with "!|", and it gets a line to itself since anything following it on the same
// line would be read as more raw text.
func (w *Writer) rawText(s string) error {
	if w.lineLen != 0 {
		if err := w.newline(); err != nil {
			return err
		}
	}
	if err := w.write(s); err != nil {
		return err
	}
	return w.newline()
}

// startLine writes the "!" that introduces a line of commands, if the current
// line hasn't been started yet.
func (w *Writer) startLine() error {
	if w.lineLen != 0 {
		return nil
	}
	return w.write("!")
}

// write emits s, splitting it across continuation lines if it would overrun.
// A line ending in a backslash continues onto the next, so the split point is
// chosen where the preceding run of backslashes is even — otherwise the
// continuation marker would pair with a literal backslash and be read as an
// escaped one instead.
func (w *Writer) write(s string) error {
	for w.lineLen+len(s) > maxLineLen {
		room := maxLineLen - w.lineLen - 1 // -1 for the "\"
		for room > 0 && trailingBackslashes(s[:room])%2 == 1 {
			room--
		}
		if room <= 0 {
			break // can't split usefully, let this line run long
		}
		if err := w.writeRaw(s[:room] + "\\"); err != nil {
			return err
		}
		if err := w.newline(); err != nil {
			return err
		}
		s = s[room:]
	}
	return w.writeRaw(s)
}

func (w *Writer) writeRaw(s string) error {
	n, err := w.w.Write([]byte(s))
	w.lineLen += n
	return err
}

func (w *Writer) newline() error {
	if _, err := w.w.Write([]byte{'\n'}); err != nil {
		return err
	}
	w.lineLen = 0
	return nil
}
