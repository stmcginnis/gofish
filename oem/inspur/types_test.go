//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"encoding/json"
	"reflect"
	"testing"
)

func ptr(f float64) *float64 { return &f }

// TestWrapperFieldsDoNotHideStandardOnes checks that no wrapper field has the
// name of a field or method of the standard type it embeds.
func TestWrapperFieldsDoNotHideStandardOnes(t *testing.T) {
	// These hold the OEM-extended version of the standard members.
	allowed := map[string]bool{
		"Thermal.Fans": true, "Power.PowerSupplies": true, "Storage.StorageControllers": true,
	}

	for _, wrapper := range []any{
		Chassis{}, Drive{}, Fan{}, Memory{}, NetworkAdapter{}, Power{}, PowerSupply{},
		ServiceRoot{}, Storage{}, StorageController{}, Thermal{},
	} {
		typ := reflect.TypeOf(wrapper)
		standard := typ.Field(0).Type
		for i := 1; i < typ.NumField(); i++ {
			name := typ.Field(i).Name
			_, isField := standard.FieldByName(name)
			_, isMethod := reflect.PointerTo(standard).MethodByName(name)
			if (isField || isMethod) && !allowed[typ.Name()+"."+name] {
				t.Errorf("%s.%s hides %s.%s", typ.Name(), name, standard, name)
			}
		}
	}
}

func TestOptionalNumberUnmarshalJSON(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    *float64
		wantErr bool
	}{
		{name: "integer", input: "54", want: ptr(54)},
		{name: "float", input: "12.140625", want: ptr(12.140625)},
		{name: "numeric string", input: `"12.20"`, want: ptr(12.20)},
		{name: "whitespace numeric string", input: `" 0.97 "`, want: ptr(0.97)},
		{name: "zero", input: `"0.00"`, want: ptr(0)},
		{name: "empty string", input: `""`, want: nil},
		{name: "null", input: "null", want: nil},
		{name: "text", input: `"NA"`, want: nil},
		{name: "invalid type", input: "{}", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var n optionalNumber
			err := json.Unmarshal([]byte(tc.input), &n)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %s, got nil", tc.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %s: %v", tc.input, err)
			}
			if tc.want == nil {
				if n.value != nil {
					t.Errorf("got %v, want nil", *n.value)
				}
				return
			}
			assertReading(t, "value", n.value, *tc.want)
		})
	}
}

func TestStringListUnmarshalJSON(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    []string
		wantErr bool
	}{
		{name: "single string", input: `"Logical Disk0"`, want: []string{"Logical Disk0"}},
		{name: "string slice", input: `["LogicalDisk0","LogicalDisk1"]`, want: []string{"LogicalDisk0", "LogicalDisk1"}},
		{name: "blank string", input: `" "`, want: nil},
		{name: "empty string", input: `""`, want: nil},
		{name: "empty slice", input: `[]`, want: []string{}},
		{name: "null", input: "null", want: nil},
		{name: "invalid type", input: "123", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got StringList
			err := json.Unmarshal([]byte(tc.input), &got)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %s, got nil", tc.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %s: %v", tc.input, err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got len %d (%v), want len %d (%v)", len(got), got, len(tc.want), tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("index %d: got %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}
