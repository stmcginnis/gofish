//
// SPDX-License-Identifier: BSD-3-Clause
//

package schemas

import (
	"net/http"
	"testing"
	"time"
)

func TestLocationURI(t *testing.T) {
	for name, tc := range map[string]struct{ location, want string }{
		"missing":             {"", ""},
		"path":                {"/redfish/v1/Tasks/1", "/redfish/v1/Tasks/1"},
		"path with query":     {"/redfish/v1/Tasks/1?a=b", "/redfish/v1/Tasks/1?a=b"},
		"absolute":            {"https://bmc.example/redfish/v1/Tasks/1", "/redfish/v1/Tasks/1"},
		"absolute with query": {"https://bmc.example/redfish/v1/Tasks/1?a=b", "/redfish/v1/Tasks/1?a=b"},
		"IPv6 and port":       {"https://[fe80::1]:8443/redfish/v1/Tasks/1", "/redfish/v1/Tasks/1"},
		"escaped path":        {"https://bmc.example/redfish/v1/Tasks/a%2Fb", "/redfish/v1/Tasks/a%2Fb"},
		// Malformed, but the path is still clear.
		"no host":    {"https:/redfish/v1/Tasks/1", "/redfish/v1/Tasks/1"},
		"empty host": {"https:///redfish/v1/Tasks/1", "/redfish/v1/Tasks/1"},
		// Not a host: some services build paths with a doubled slash.
		"doubled slash": {"//redfish/v1/Tasks/1", "//redfish/v1/Tasks/1"},
		"not a URL":     {"https://bmc.example:port/Tasks/1", "https://bmc.example:port/Tasks/1"},
	} {
		t.Run(name, func(t *testing.T) {
			header := http.Header{}
			header.Set("Location", tc.location)
			AssertEqual(t, tc.want, LocationURI(header))
		})
	}
}

func TestParseRetryAfter(t *testing.T) {
	testCases := map[string]struct {
		input     string
		output    time.Time
		expectErr string
	}{
		"date value": {
			input:  "Wed, 21 Oct 2015 07:28:00 GMT",
			output: time.Date(2015, 10, 21, 7, 28, 0, 0, time.UTC),
		},
		"seconds": {
			input:  "120",
			output: time.Now().Add(120 * time.Second),
		},
		"blank input": {
			input:     "",
			expectErr: ErrIsEmpty.Error(),
		},
		"negative seconds": {
			input:     "-120",
			expectErr: ErrIsNegative.Error(),
		},
		"junk": {
			input:     "not a date",
			expectErr: "neither",
		},
	}

	for name, testCase := range testCases {
		testCase := testCase // to support go 1.21
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			res, err := ParseRetryAfter(testCase.input)
			if testCase.expectErr != "" {
				RequireErrorContains(t, err, testCase.expectErr)
			} else {
				RequireNoError(t, err)
				expectedTime := testCase.output.UnixMilli()
				actualTime := res.UnixMilli()

				AssertInDelta(t, expectedTime, actualTime, 100)
			}
		})
	}
}
