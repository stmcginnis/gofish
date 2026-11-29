//
// SPDX-License-Identifier: BSD-3-Clause
//

package schemas

import (
	"fmt"
	"math"
	"testing"
)

func TestToFloat64(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want *float64
	}{
		{name: "numeric string", in: "6.0", want: float64Ptr(6.0)},
		{name: "integer string", in: "12", want: float64Ptr(12.0)},
		{name: "padded string", in: " 6.0 ", want: float64Ptr(6.0)},
		{name: "tab padded string", in: "\t12\n", want: float64Ptr(12.0)},
		{name: "float64", in: 6.0, want: float64Ptr(6.0)},
		{name: "zero", in: 0.0, want: float64Ptr(0.0)},
		{name: "negative", in: "-1.5", want: float64Ptr(-1.5)},
		{name: "nil", in: nil, want: nil},
		{name: "empty string", in: "", want: nil},
		{name: "whitespace only", in: "   ", want: nil},
		{name: "N/A", in: "N/A", want: nil},
		{name: "NaN", in: "NaN", want: nil},
		{name: "nan lowercase", in: "nan", want: nil},
		{name: "padded NaN", in: " NaN ", want: nil},
		{name: "Inf", in: "Inf", want: nil},
		{name: "+Inf", in: "+Inf", want: nil},
		{name: "-Inf", in: "-Inf", want: nil},
		{name: "inf lowercase", in: "inf", want: nil},
		{name: "infinity", in: "infinity", want: nil},
		{name: "INFINITY", in: "INFINITY", want: nil},
		{name: "+infinity", in: "+infinity", want: nil},
		{name: "-infinity", in: "-Infinity", want: nil},
		{name: "padded Inf", in: " Inf ", want: nil},
		{name: "float64 NaN", in: math.NaN(), want: nil},
		{name: "float64 +Inf", in: math.Inf(1), want: nil},
		{name: "float64 -Inf", in: math.Inf(-1), want: nil},
		// Overflow of float64 is non-finite, so it is rejected.
		{name: "overflow string", in: "1e400", want: nil},
		{name: "negative overflow string", in: "-1e400", want: nil},
		// Underflow rounds to zero; a range error must not be treated as nil.
		{name: "underflow string", in: "1e-400", want: float64Ptr(0)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := toFloat64(tt.in)
			assertFloat64Ptr(t, tt.want, got)
		})
	}
}

func TestToFloat32(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want *float32
	}{
		{name: "numeric string", in: "6.0", want: float32Ptr(6.0)},
		{name: "integer string", in: "12", want: float32Ptr(12.0)},
		{name: "padded string", in: " 6.0 ", want: float32Ptr(6.0)},
		{name: "float32", in: float32(6.0), want: float32Ptr(6.0)},
		{name: "float64", in: 6.0, want: float32Ptr(6.0)},
		{name: "int", in: 12, want: float32Ptr(12.0)},
		{name: "zero", in: 0.0, want: float32Ptr(0.0)},
		{name: "nil", in: nil, want: nil},
		// Unparseable strings still decode as 0, matching the historical
		// toFloat32 behavior used by Power and Voltage lenient fields.
		{name: "empty string", in: "", want: float32Ptr(0.0)},
		{name: "N/A", in: "N/A", want: float32Ptr(0.0)},
		{name: "NaN", in: "NaN", want: nil},
		{name: "nan lowercase", in: "nan", want: nil},
		{name: "padded NaN", in: " NaN ", want: nil},
		{name: "Inf", in: "Inf", want: nil},
		{name: "+Inf", in: "+Inf", want: nil},
		{name: "-Inf", in: "-Inf", want: nil},
		{name: "infinity", in: "infinity", want: nil},
		{name: "INFINITY", in: "INFINITY", want: nil},
		{name: "padded Inf", in: " Inf ", want: nil},
		{name: "float32 NaN", in: float32(math.NaN()), want: nil},
		{name: "float32 +Inf", in: float32(math.Inf(1)), want: nil},
		{name: "float32 -Inf", in: float32(math.Inf(-1)), want: nil},
		{name: "float64 NaN", in: math.NaN(), want: nil},
		{name: "float64 +Inf", in: math.Inf(1), want: nil},
		{name: "float64 -Inf", in: math.Inf(-1), want: nil},
		// Overflow of a finite value, whether sent as a string or a number,
		// clamps to the float32 range. Literal Inf/NaN still decode as nil.
		{name: "overflow string", in: "1e40", want: float32Ptr(math.MaxFloat32)},
		{name: "negative overflow string", in: "-1e40", want: float32Ptr(-math.MaxFloat32)},
		{name: "float64 overflow", in: math.MaxFloat64, want: float32Ptr(math.MaxFloat32)},
		{name: "float64 negative overflow", in: -math.MaxFloat64, want: float32Ptr(-math.MaxFloat32)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := toFloat32(tt.in)
			assertFloat32Ptr(t, tt.want, got)
		})
	}
}

func TestToInt(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want *int
	}{
		{name: "integer string", in: "12", want: intPtr(12)},
		{name: "padded string", in: " 6 ", want: intPtr(6)},
		{name: "fractional string", in: "6.0", want: intPtr(6)},
		{name: "int", in: 12, want: intPtr(12)},
		{name: "nil", in: nil, want: nil},
		{name: "NaN", in: "NaN", want: nil},
		{name: "Inf", in: "Inf", want: nil},
		{name: "-Inf", in: "-Inf", want: nil},
		{name: "padded Inf", in: " Inf ", want: nil},
		// 16777217 is 2^24+1, which is not representable in float32.
		{name: "padded large integer string", in: " 16777217 ", want: intPtr(16777217)},
		{name: "large float64", in: float64(16777217), want: intPtr(16777217)},
		{name: "large fractional string", in: "16777217.0", want: intPtr(16777217)},
		// Conversion of a finite float outside the int range is
		// implementation-defined in Go (amd64 wraps to MinInt, arm64
		// saturates). Clamp to MaxInt/MinInt so the result is portable.
		{name: "overflow float64", in: 1e40, want: intPtr(math.MaxInt)},
		{name: "underflow float64", in: -1e40, want: intPtr(math.MinInt)},
		{name: "overflow string", in: "1e40", want: intPtr(math.MaxInt)},
		{name: "underflow string", in: "-1e40", want: intPtr(math.MinInt)},
		{name: "float32 max", in: float32(math.MaxFloat32), want: intPtr(math.MaxInt)},
		{name: "just above MaxInt64", in: 9.3e18, want: intPtr(math.MaxInt)},
		{name: "just below MinInt64", in: -9.3e18, want: intPtr(math.MinInt)},
		// 9223372036854775807 is 2^63-1, which float64 rounds up to 2^63.
		{name: "MaxInt rounded to 2^63", in: 9223372036854775807.0, want: intPtr(math.MaxInt)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := toInt(tt.in)
			switch {
			case tt.want == nil && got == nil:
			case tt.want == nil || got == nil:
				t.Errorf("toInt(%#v) = %s, want %s", tt.in, formatIntPtr(got), formatIntPtr(tt.want))
			case *got != *tt.want:
				t.Errorf("toInt(%#v) = %d, want %d", tt.in, *got, *tt.want)
			}
		})
	}
}

func float64Ptr(f float64) *float64 { return &f }
func float32Ptr(f float32) *float32 { return &f }
func intPtr(i int) *int             { return &i }

func assertFloat64Ptr(t *testing.T, want, got *float64) {
	t.Helper()
	switch {
	case want == nil && got == nil:
	case want == nil && got != nil:
		t.Errorf("got %v, want nil", *got)
	case want != nil && got == nil:
		t.Errorf("got nil, want %v", *want)
	case *got != *want:
		t.Errorf("got %v, want %v", *got, *want)
	}
}

func assertFloat32Ptr(t *testing.T, want, got *float32) {
	t.Helper()
	switch {
	case want == nil && got == nil:
	case want == nil && got != nil:
		t.Errorf("got %v, want nil", *got)
	case want != nil && got == nil:
		t.Errorf("got nil, want %v", *want)
	case *got != *want:
		t.Errorf("got %v, want %v", *got, *want)
	}
}

func formatIntPtr(v *int) string {
	if v == nil {
		return "nil"
	}
	return fmt.Sprintf("%d", *v)
}
