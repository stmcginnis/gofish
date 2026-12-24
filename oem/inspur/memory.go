//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"errors"

	"github.com/stmcginnis/gofish/schemas"
)

// Memory extends schemas.Memory with Inspur/Kaytus OEM fields.
type Memory struct {
	schemas.Memory

	OEMODataType  string
	AssetTag      string
	Voltage       *int
	CertifyResult *int
	CertifyState  string
	Technology    string
}

// FromMemory converts a standard Memory object to the OEM implementation.
func FromMemory(memory *schemas.Memory) (*Memory, error) {
	if memory == nil {
		return nil, errors.New("memory cannot be nil")
	}

	out := Memory{
		Memory: *memory,
	}

	var oem struct {
		ODataType     string `json:"@odata.type"`
		AssetTag      string `json:"AssetTag"`
		Voltage       *int   `json:"Voltage"`
		CertifyResult *int   `json:"CertifyResult"`
		CertifyState  string `json:"CertifyState"`
		Technology    string `json:"Technology"`
	}

	if err := unmarshalPublicOEM(memory.OEM, &oem); err != nil {
		return nil, err
	}

	out.OEMODataType = oem.ODataType
	out.AssetTag = oem.AssetTag
	out.Voltage = oem.Voltage
	out.CertifyResult = oem.CertifyResult
	out.CertifyState = oem.CertifyState
	out.Technology = oem.Technology

	out.SetClient(memory.GetClient())
	return &out, nil
}
