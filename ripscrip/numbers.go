package ripscrip

import "fmt"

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

// TODO: UltraNums
// The second method of numeric encoding was introduced in RIPscrip 2.0. It has been called
// UltraNum, and is based around a base-64 encoding scheme. Similar to MegaNums, UltraNums use
// the same 36 characters for the lower part of the encoding spectrum. The next sequences of
// encoded values are the lowercase letters 'a' through 'z' and the symbols '#' and '&'. This
// provides for 64 separate values that can be encoded into a single byte of data. This allows
// you to store even larger numbers in a smaller space than MegaNums permitted.
