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

// optionalNumber decodes a JSON number or a numeric string.
// Inspur M6 BMCs encode several numeric PSU readings as strings while M7 and
// Kaytus BMCs encode them as JSON numbers. A null or a string that is not a
// number, such as "" or "NA", means there is no reading and leaves value as is.
type optionalNumber struct {
	value *float64
}

// UnmarshalJSON implements json.Unmarshaler for optionalNumber.
func (n *optionalNumber) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return nil
	}

	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}

		if f, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
			n.value = &f
		}
		return nil
	}

	var f float64
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}

	n.value = &f
	return nil
}

// StringList decodes either a single JSON string or a JSON array of strings.
// Inspur M6 and M7/Kaytus differ between scalar and array representations for
// fields such as Drive VolumeName and NetworkAdapter NetworkTechnology. A blank
// string decodes as an empty list.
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

	if strings.TrimSpace(single) == "" {
		*s = nil
		return nil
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
