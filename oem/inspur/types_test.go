//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"encoding/json"
	"testing"
)

func TestNumberUnmarshalJSON(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    Number
		wantErr bool
	}{
		{name: "integer", input: "54", want: 54},
		{name: "float", input: "12.140625", want: 12.140625},
		{name: "numeric string", input: `"12.20"`, want: 12.20},
		{name: "whitespace numeric string", input: `" 0.97 "`, want: 0.97},
		{name: "empty string", input: `""`, want: 0},
		{name: "null", input: "null", want: 0},
		{name: "invalid string", input: `"NA"`, wantErr: true},
		{name: "invalid type", input: "{}", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got Number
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
			if got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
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
