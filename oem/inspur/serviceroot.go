//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"errors"

	"github.com/stmcginnis/gofish"
)

// ServiceRoot extends gofish.Service with Inspur/Kaytus OEM fields.
type ServiceRoot struct {
	gofish.Service

	OEMODataType    string
	Manufacturer    string
	Model           string
	SerialNumber    string
	ManagementIPv4  string
	ManagementIPv6  string
	MACAddress      string
	HostName        string
	PowerStatus     string
	OfficialWebsite string
	BoardID         string
	PlatformInfo    string
	ProcessorModel  string
	AlertInfo       string
	CustomLanguage  *bool
	Kerberos        *bool
	PFRType         *bool
}

// FromServiceRoot converts a standard ServiceRoot object to the OEM implementation.
func FromServiceRoot(sr *gofish.Service) (*ServiceRoot, error) {
	if sr == nil {
		return nil, errors.New("service root cannot be nil")
	}

	out := ServiceRoot{
		Service: *sr,
	}

	var oem struct {
		ODataType       string `json:"@odata.type"`
		Manufacturer    string `json:"Manufacturer"`
		Model           string `json:"Model"`
		SerialNumber    string `json:"SerialNumber"`
		SN              string `json:"SN"`
		ManagementIPv4  string `json:"ManagementIPv4"`
		ManagementIP    string `json:"Management IP"`
		ManagementIPv6  string `json:"ManagementIPv6"`
		MACAddress      string `json:"MACAddress"`
		HostName        string `json:"HostName"`
		PowerStatus     string `json:"PowerStatus"`
		OfficialWebsite string `json:"OfficialWebsite"`
		BoardID         string `json:"BoardId"`
		PlatformInfo    string `json:"PlatformInfo"`
		ProcessorModel  string `json:"ProcessorModel"`
		AlertInfo       string `json:"AlertInfo"`
		CustomLanguage  *bool  `json:"CustomLanguage"`
		Kerberos        *bool  `json:"Kerberos"`
		PFRType         *bool  `json:"PFRType"`
	}

	if err := unmarshalPublicOEM(sr.OEM, &oem); err != nil {
		return nil, err
	}

	out.OEMODataType = oem.ODataType
	out.Manufacturer = oem.Manufacturer
	out.Model = oem.Model
	out.SerialNumber = oem.SerialNumber
	if out.SerialNumber == "" {
		out.SerialNumber = oem.SN
	}
	out.ManagementIPv4 = oem.ManagementIPv4
	if out.ManagementIPv4 == "" {
		out.ManagementIPv4 = oem.ManagementIP
	}
	out.ManagementIPv6 = oem.ManagementIPv6
	out.MACAddress = oem.MACAddress
	out.HostName = oem.HostName
	out.PowerStatus = oem.PowerStatus
	out.OfficialWebsite = oem.OfficialWebsite
	out.BoardID = oem.BoardID
	out.PlatformInfo = oem.PlatformInfo
	out.ProcessorModel = oem.ProcessorModel
	out.AlertInfo = oem.AlertInfo
	out.CustomLanguage = oem.CustomLanguage
	out.Kerberos = oem.Kerberos
	out.PFRType = oem.PFRType

	out.SetClient(sr.GetClient())
	return &out, nil
}
