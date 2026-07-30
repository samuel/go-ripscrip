package ripscrip

import (
	"fmt"
	"io"
	"reflect"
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
	cmdTyp := reflect.TypeOf(cmd)
	if cmdTyp.Kind() == reflect.Pointer {
		cmdTyp = cmdTyp.Elem()
	}
	cmdKey := commandTypes[cmdTyp]

	var cmdStr string
	if cmdKey.level == 0 {
		cmdStr = string(rune(cmdKey.cmd))
	} else {
		cmdStr = fmt.Sprintf("%d%c", cmdKey.level, cmdKey.cmd)
	}

	info := infoForStruct(cmdTyp)
	if len(info.fields) != 0 {
		val := reflect.ValueOf(cmd)
		if val.Kind() == reflect.Pointer {
			val = val.Elem()
		}
		for _, f := range info.fields {
			field := val.Field(f.index)
			switch field.Kind() {
			case reflect.Int:
				num, err := encodeMegaNum(int(field.Int()), f.size)
				if err != nil {
					return err
				}
				cmdStr += num
			case reflect.String:
				cmdStr += field.String()
			default:
				return fmt.Errorf("unsupported field type %s", field.Kind())
			}
		}
	}
	return w.command(cmdStr)
}

func (w *Writer) command(s string) error {
	// TODO: handle long commands by wrapping
	if len(s)+w.lineLen > 80 {
		if _, err := w.w.Write([]byte{'\n'}); err != nil {
			return err
		}
		w.lineLen = 0
	}
	if w.lineLen == 0 {
		n, err := w.w.Write([]byte("!"))
		w.lineLen += n
		if err != nil {
			return err
		}
	}
	n, err := w.w.Write([]byte("|" + s))
	w.lineLen += n
	return err
}
