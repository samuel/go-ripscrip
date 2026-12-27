package ripscrip

import "testing"

var megaNumTestCases = map[string]int{
	"0":    0,
	"9":    9,
	"A":    10,
	"Z":    35,
	"0XPM": 43690,
	"1BLC": 61680,
}

func TestEncodeMegaNum(t *testing.T) {
	for exp, v := range megaNumTestCases {
		mn, err := encodeMegaNum(v, len(exp))
		if err != nil {
			t.Errorf("encodeMegaNum(%d, %d) failed with %s", v, len(exp), err)
		} else if mn != exp {
			t.Errorf("encodeMegaNum(%d, %d) = %q, expected %q", v, len(exp), mn, exp)
		}
	}
}

func TestDecodeMegaNum(t *testing.T) {
	for mn, exp := range megaNumTestCases {
		v, err := decodeMegaNum(mn)
		if err != nil {
			t.Errorf("decodeMegaNum(%q) failed with %s", mn, err)
		} else if v != exp {
			t.Errorf("decodeMegaNum(%q) = %d, expected %d", mn, v, exp)
		}
	}
}
