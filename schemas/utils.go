//
// SPDX-License-Identifier: BSD-3-Clause
//

package schemas

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
)

func parseString(val any) string {
	switch id := val.(type) {
	case string:
		return id
	case json.Number:
		return id.String()
	case int:
		return strconv.Itoa(id)
	case float32:
		return strconv.Itoa(int(id))
	case float64:
		return strconv.Itoa(int(id))
	}

	return ""
}

// parseFloat reads a decimal string as a float of the given bit size.
// strconv.ErrRange is reported alongside the parsed value so the caller can
// tell overflow (±Inf) from a literal "Inf" or "NaN", which parse with a
// nil error. Underflow is a finite 0, with or without ErrRange depending
// on the Go version.
func parseFloat(s string, bitSize int) (f float64, outOfRange bool, ok bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), bitSize)
	switch {
	case err == nil:
		return f, false, true
	case errors.Is(err, strconv.ErrRange):
		return f, true, true
	default:
		return 0, false, false
	}
}

func toFloat32(val any) *float32 {
	if val == nil {
		return nil
	}

	var ret float32 = 0.0
	switch valu := val.(type) {
	case string:
		fl, outOfRange, ok := parseFloat(valu, 32)
		if !ok {
			break
		}
		if nonFinite(fl) {
			// Literal "Inf"/"NaN" parse without ErrRange and stay nil.
			// A finite value that overflows float32 comes back as Inf
			// with ErrRange and is clamped, matching the numeric path.
			if outOfRange {
				if math.IsInf(fl, -1) {
					ret = -math.MaxFloat32
				} else {
					ret = math.MaxFloat32
				}
				break
			}
			return nil
		}
		ret = float32(fl)
	case int:
		ret = float32(valu)
	case float32:
		if nonFinite(float64(valu)) {
			return nil
		}
		ret = valu
	case float64:
		if nonFinite(valu) {
			return nil
		}
		conv := float32(valu)
		if math.IsInf(float64(conv), 1) {
			// Too big, return float32 max as a fallback
			ret = math.MaxFloat32
		} else if math.IsInf(float64(conv), 0) {
			// Too large negative
			ret = -math.MaxFloat32
		} else {
			ret = conv
		}
	}

	return &ret
}

// floatToInt converts a finite float64 to int, clamping values outside the
// int range to MaxInt or MinInt. A direct int(f) conversion of a finite
// out-of-range value is implementation-defined (amd64 yields MinInt,
// arm64 saturates), so the clamp keeps the result portable. NaN and Inf
// return nil. float64(MaxInt) rounds up to 2^63 on 64-bit int, so any
// value at or above that bound is treated as overflow; MinInt is exact,
// so only values strictly below it underflow.
func floatToInt(f float64) *int {
	if nonFinite(f) {
		return nil
	}
	var i int
	switch {
	case f >= float64(math.MaxInt):
		i = math.MaxInt
	case f < float64(math.MinInt):
		i = math.MinInt
	default:
		i = int(f)
	}
	return &i
}

func toInt(val any) *int {
	if val == nil {
		return nil
	}

	switch v := val.(type) {
	case int:
		return &v
	case string:
		if i, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return &i
		}
		f, _, ok := parseFloat(v, 64)
		if !ok {
			// Unparseable strings still decode as 0, matching toFloat32.
			z := 0
			return &z
		}
		return floatToInt(f)
	case float64:
		return floatToInt(v)
	case float32:
		return floatToInt(float64(v))
	}

	f := toFloat32(val)
	if f == nil {
		return nil
	}
	return floatToInt(float64(*f))
}

// toFloat64 converts a JSON number or numeric string to a float64. It trims
// leading and trailing whitespace on strings. It returns nil for a missing
// value, a string that is not a number, or a non-finite value such as NaN
// or Inf, including overflow such as "1e400". Underflow such as "1e-400"
// decodes as 0.
func toFloat64(val any) *float64 {
	switch v := val.(type) {
	case float64:
		if nonFinite(v) {
			return nil
		}
		return &v
	case string:
		f, _, ok := parseFloat(v, 64)
		if !ok || nonFinite(f) {
			return nil
		}
		return &f
	}
	return nil
}

func nonFinite(f float64) bool {
	return math.IsNaN(f) || math.IsInf(f, 0)
}
