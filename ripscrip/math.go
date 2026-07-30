package ripscrip

import "math"

const (
	deg2rad = math.Pi / 180.0
	rad2deg = 180 / math.Pi
)

// maxCoord bounds the values roundToInt returns. It's far outside any drawable
// coordinate, but keeps NaN and infinities from turning into huge integers that
// make the drawing loops run effectively forever.
const maxCoord = 1 << 20

func roundToInt(val float64) int {
	switch {
	case math.IsNaN(val):
		return 0
	case val > maxCoord:
		return maxCoord
	case val < -maxCoord:
		return -maxCoord
	}
	if val > 0 {
		if math.Mod(val, 1) >= 0.5 {
			return int(val) + 1
		}
	} else if math.Mod(val, 1) <= -0.5 {
		return int(val) - 1
	}
	return int(val)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// func clampInt(v, min, max int) int {
// 	if v < min {
// 		return min
// 	}
// 	if v > max {
// 		return max
// 	}
// 	return v
// }

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// func signInt(v int) int {
// 	if v < 0 {
// 		return -1
// 	}
// 	return 1
// }
