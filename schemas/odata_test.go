//
// SPDX-License-Identifier: BSD-3-Clause
//

package schemas

import "testing"

func TestBuildQuery(t *testing.T) {
	expandAll := WithCollectionQueryOpts(WithExpand(ExpandOptionAsterisk))
	for _, tc := range []struct {
		name, uri, want string
		opts            []QueryGroupOption
		defaults        []QueryGroupOption
	}{
		{"no query", "/redfish/v1/Chassis", "/redfish/v1/Chassis?$expand=*", []QueryGroupOption{expandAll}, nil},
		{"existing query", "/logs?$skip=50", "/logs?$skip=50&$expand=*", []QueryGroupOption{expandAll}, nil},
		{
			"existing expand", "/logs?$skip=50&$expand=*", "/logs?$skip=50&$expand=*",
			[]QueryGroupOption{WithCollectionQueryOpts(WithExpand(ExpandOptionPeriod), WithExpandLevel(2))}, nil,
		},
		{"encoded expand", "/logs?%24expand=*", "/logs?%24expand=*", []QueryGroupOption{expandAll}, nil},
		{"no expand", "/logs?$skip=50", "/logs?$skip=50", nil, nil},
		{"default expand", "/logs?$skip=50", "/logs?$skip=50&$expand=*", nil, []QueryGroupOption{expandAll}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &TestClient{}
			c.Settings.DefaultQueryOptions = tc.defaults
			if got := BuildQuery(c, tc.uri, true, tc.opts...); got != tc.want {
				t.Errorf("expected %q, got %q", tc.want, got)
			}
		})
	}
}

// TestBuildQueryGroupKeepsDefaultOptions verifies that per-request options are
// not written into spare capacity of the client's default options. Concurrent
// requests share that slice, so they would overwrite each other's options.
func TestBuildQueryGroupKeepsDefaultOptions(t *testing.T) {
	defaults := make([]QueryGroupOption, 0, 2)
	defaults = append(defaults, WithCollectionQueryOpts(WithExpand(ExpandOptionPeriod)))
	c := &TestClient{}
	c.Settings.DefaultQueryOptions = defaults

	group := BuildQueryGroup(c, WithCollectionQueryOpts(WithExpand(ExpandOptionAsterisk)))
	if got := group.QueryCollection.expand; got != ExpandOptionAsterisk {
		t.Errorf("expected the request option to override the default, got %q", got)
	}
	if defaults[:2][1] != nil {
		t.Error("request option was written into the client's default options")
	}
}
