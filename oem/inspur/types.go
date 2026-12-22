//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// Namespace is the Redfish OEM key used by Inspur and Kaytus BMCs.
const Namespace = "Public"

// Number decodes a JSON number or a numeric string.
// Inspur M6 BMCs encode several numeric PSU readings as strings while M7 and
// Kaytus BMCs encode them as JSON numbers.
type Number float64

// UnmarshalJSON implements json.Unmarshaler for Number.
func (n *Number) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return nil
	}

	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}

		s = strings.TrimSpace(s)
		if s == "" {
			return nil
		}

		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return err
		}

		*n = Number(f)
		return nil
	}

	var f float64
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}

	*n = Number(f)
	return nil
}

// StringList decodes either a single JSON string or a JSON array of strings.
// Inspur M6 and M7/Kaytus differ between scalar and array representations for
// fields such as Drive VolumeName and NetworkAdapter NetworkTechnology.
type StringList []string

// UnmarshalJSON implements json.Unmarshaler for StringList.
func (s *StringList) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return nil
	}

	if b[0] == '[' {
		var list []string
		if err := json.Unmarshal(b, &list); err != nil {
			return err
		}

		*s = list
		return nil
	}

	var single string
	if err := json.Unmarshal(b, &single); err != nil {
		return err
	}

	*s = StringList{single}
	return nil
}

type odataLink struct {
	ODataID string `json:"@odata.id"`
}

func unmarshalPublicOEM(raw json.RawMessage, dst any) error {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return nil
	}

	var envelope struct {
		Public json.RawMessage `json:"Public"`
	}
	if err := json.Unmarshal(b, &envelope); err != nil {
		return err
	}

	pub := bytes.TrimSpace(envelope.Public)
	if len(pub) == 0 || bytes.Equal(pub, []byte("null")) {
		return nil
	}

	return json.Unmarshal(pub, dst)
}
