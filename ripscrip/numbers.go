package ripscrip

import (
	"errors"
	"fmt"
)

// errMegaNumSize is a bad struct tag, not bad input.
var errMegaNumSize = errors.New("missing valid MegaNum size > 0")

// Numbers are encoded as MegaNums, which are base 36. RIPscrip 2.0 adds UltraNums,
// which are base 64 and aren't supported.

func encodeMegaNum(value, size int) (string, error) {
	if value < 0 {
		return "", fmt.Errorf("%d is negative, which a MegaNum can't hold", value)
	}
	origValue := value
	b := make([]byte, size)
	for i := size - 1; i >= 0; i-- {
		n := value % 36
		value /= 36
		if n < 10 {
			b[i] = byte(n + '0')
		} else {
			b[i] = byte(n - 10 + 'A')
		}
	}
	if value != 0 {
		return "", fmt.Errorf("%d is too large for a MegaNum of size %d", origValue, size)
	}
	return string(b), nil
}

func decodeMegaNum(mn string) (int, error) {
	var v int
	for _, c := range mn {
		var n int
		switch {
		case c >= '0' && c <= '9':
			n = int(c) - '0'
		case c >= 'A' && c <= 'Z':
			n = int(c) - 'A' + 10
		default:
			return 0, fmt.Errorf("invalid MegaNum character %c", c)
		}
		v = (v * 36) + n
	}
	return v, nil
}
