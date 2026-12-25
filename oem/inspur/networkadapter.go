//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"errors"

	"github.com/stmcginnis/gofish/schemas"
)

// NetworkAdapter extends schemas.NetworkAdapter with Inspur/Kaytus OEM fields.
// OEMNetworkPorts holds the port URIs from the OEM section; the NetworkPorts
// method still fetches the standard ports.
type NetworkAdapter struct {
	schemas.NetworkAdapter

	OEMODataType      string
	State             string
	CardManufacturer  string
	CardModel         string
	Type              string
	CurrentLinkSpeed  string
	MaxLinkSpeed      string
	PortNumber        int
	FirmwareVersion   string
	NetworkTechnology StringList
	Position          string
	DeviceLocator     string
	SlotNumber        *int
	OEMNetworkPorts   []string
}

// FromNetworkAdapter converts a standard NetworkAdapter object to the OEM implementation.
func FromNetworkAdapter(adapter *schemas.NetworkAdapter) (*NetworkAdapter, error) {
	if adapter == nil {
		return nil, errors.New("network adapter cannot be nil")
	}

	out := NetworkAdapter{
		NetworkAdapter: *adapter,
	}

	var oem struct {
		ODataType         string      `json:"@odata.type"`
		State             string      `json:"State"`
		CardManufacturer  string      `json:"CardManufacturer"`
		CardModel         string      `json:"CardModel"`
		Type              string      `json:"Type"`
		CurrentLinkSpeed  string      `json:"CurrentLinkSpeed"`
		MaxLinkSpeed      string      `json:"MaxLinkSpeed"`
		PortNumber        int         `json:"PortNumber"`
		FirmwareVersion   string      `json:"FirmwareVersion"`
		NetworkTechnology StringList  `json:"NetworkTechnology"`
		Position          string      `json:"Position"`
		DeviceLocator     string      `json:"DeviceLocator"`
		SlotNumber        *int        `json:"SlotNumber"`
		NetworkPorts      []odataLink `json:"NetworkPorts"`
	}

	if err := unmarshalPublicOEM(adapter.OEM, &oem); err != nil {
		return nil, err
	}

	out.OEMODataType = oem.ODataType
	out.State = oem.State
	out.CardManufacturer = oem.CardManufacturer
	out.CardModel = oem.CardModel
	out.Type = oem.Type
	out.CurrentLinkSpeed = oem.CurrentLinkSpeed
	out.MaxLinkSpeed = oem.MaxLinkSpeed
	out.PortNumber = oem.PortNumber
	out.FirmwareVersion = oem.FirmwareVersion
	out.NetworkTechnology = oem.NetworkTechnology
	out.Position = oem.Position
	out.DeviceLocator = oem.DeviceLocator
	out.SlotNumber = oem.SlotNumber
	if len(oem.NetworkPorts) > 0 {
		out.OEMNetworkPorts = make([]string, 0, len(oem.NetworkPorts))
		for i := range oem.NetworkPorts {
			out.OEMNetworkPorts = append(out.OEMNetworkPorts, oem.NetworkPorts[i].ODataID)
		}
	}

	out.SetClient(adapter.GetClient())
	return &out, nil
}
