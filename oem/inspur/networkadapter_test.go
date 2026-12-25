//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"encoding/json"
	"testing"

	"github.com/stmcginnis/gofish/schemas"
)

// Inspur NF5180M6 NetworkAdapter payload (sanitized).
// Note: M6 firmware contains a vendor typo ("FirmwireVersion") which is intentionally
// not worked around; only standard "FirmwareVersion" is decoded.
const m6NetworkAdapterBody = `{
	"@odata.id": "/redfish/v1/Chassis/1/NetworkAdapters/outboardPCIeCard0",
	"@odata.type": "#NetworkAdapter.v1_5_0.NetworkAdapter",
	"Id": "outboardPCIeCard0",
	"Name": "outboardPCIeCard0",
	"Oem": {
		"Public": {
			"State": "Enabled",
			"CardManufacturer": "NVIDIA",
			"Type": "#CPU1_PE1_P0_R15_SL1",
			"CurrentLinkSpeed": "GEN3",
			"PortNumber": 2,
			"FirmwireVersion": "16.34.1002",
			"CardModel": "2*25GE",
			"NetworkTechnology": ["Ethernet"],
			"Position": "Outboard",
			"DeviceLocator": "CPU1_PE1_PCIE0",
			"SlotNumber": 21,
			"NetworkPorts": [
				{"@odata.id": "/redfish/v1/Chassis/1/NetworkAdapters/outboardPCIeCard0/NetworkPorts/1"},
				{"@odata.id": "/redfish/v1/Chassis/1/NetworkAdapters/outboardPCIeCard0/NetworkPorts/2"}
			]
		}
	}
}`

// Inspur NF5280-M7 NetworkAdapter payload (sanitized).
const m7NetworkAdapterBody = `{
	"@odata.id": "/redfish/v1/Chassis/1/NetworkAdapters/outboardPCIeCard0",
	"@odata.type": "#NetworkAdapter.v1_5_0.NetworkAdapter",
	"Id": "outboardPCIeCard0",
	"Name": "outboardPCIeCard0",
	"Oem": {
		"Public": {
			"CardManufacturer": "NVIDIA",
			"CurrentLinkSpeed": "GEN4",
			"PortNumber": 2,
			"FirmwareVersion": "26.36.1010",
			"CardModel": "2*25GE",
			"NetworkTechnology": "Ethernet",
			"Position": "Outboard",
			"DeviceLocator": "#CPU0_PE2_AC_PCIE1",
			"SlotNumber": null
		}
	}
}`

// Kaytus KR1280 NetworkAdapter payload (sanitized).
const kaytusNetworkAdapterBody = `{
	"@odata.id": "/redfish/v1/Chassis/1/NetworkAdapters/outboardPCIeCard4",
	"@odata.type": "#NetworkAdapter.v1_5_0.NetworkAdapter",
	"Id": "outboardPCIeCard4",
	"Name": "outboardPCIeCard4",
	"Oem": {
		"Public": {
			"CardManufacturer": "NVIDIA",
			"CardModel": "ENFM6251-SP2",
			"CurrentLinkSpeed": "GEN4",
			"DeviceLocator": "CPU1_PE2_AC_R_OCP1",
			"FirmwareVersion": "26.42.1000",
			"MaxLinkSpeed": "GEN4",
			"NetworkPorts": [
				{"@odata.id": "/redfish/v1/Chassis/1/NetworkAdapters/outboardPCIeCard4/NetworkPorts/1"},
				{"@odata.id": "/redfish/v1/Chassis/1/NetworkAdapters/outboardPCIeCard4/NetworkPorts/2"}
			],
			"NetworkTechnology": "Ethernet",
			"PortNumber": 2,
			"Position": "Outboard",
			"SlotNumber": 158,
			"State": "Enabled"
		}
	}
}`

func TestFromNetworkAdapter(t *testing.T) {
	t.Run("M6", func(t *testing.T) {
		var na schemas.NetworkAdapter
		if err := json.Unmarshal([]byte(m6NetworkAdapterBody), &na); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		got, err := FromNetworkAdapter(&na)
		if err != nil {
			t.Fatalf("FromNetworkAdapter: %v", err)
		}
		if got.CardManufacturer != "NVIDIA" || got.CardModel != "2*25GE" || got.CurrentLinkSpeed != "GEN3" {
			t.Errorf("unexpected adapter info: %+v", got)
		}
		if got.FirmwareVersion != "" {
			t.Errorf("expected empty FirmwareVersion when only vendor typo is present, got %q", got.FirmwareVersion)
		}
		if len(got.NetworkTechnology) != 1 || got.NetworkTechnology[0] != "Ethernet" {
			t.Errorf("got NetworkTechnology=%v", got.NetworkTechnology)
		}
		if got.SlotNumber == nil || *got.SlotNumber != 21 || len(got.OEMNetworkPorts) != 2 {
			t.Errorf("unexpected slot/ports: slot=%v ports=%v", got.SlotNumber, got.OEMNetworkPorts)
		}
	})

	t.Run("M7", func(t *testing.T) {
		var na schemas.NetworkAdapter
		if err := json.Unmarshal([]byte(m7NetworkAdapterBody), &na); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		got, err := FromNetworkAdapter(&na)
		if err != nil {
			t.Fatalf("FromNetworkAdapter: %v", err)
		}
		if got.FirmwareVersion != "26.36.1010" || got.CurrentLinkSpeed != "GEN4" {
			t.Errorf("unexpected M7 adapter: fw=%q speed=%q", got.FirmwareVersion, got.CurrentLinkSpeed)
		}
		if len(got.NetworkTechnology) != 1 || got.NetworkTechnology[0] != "Ethernet" {
			t.Errorf("got NetworkTechnology=%v", got.NetworkTechnology)
		}
	})

	t.Run("Kaytus", func(t *testing.T) {
		var na schemas.NetworkAdapter
		if err := json.Unmarshal([]byte(kaytusNetworkAdapterBody), &na); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		got, err := FromNetworkAdapter(&na)
		if err != nil {
			t.Fatalf("FromNetworkAdapter: %v", err)
		}
		if got.FirmwareVersion != "26.42.1000" || got.MaxLinkSpeed != "GEN4" || got.State != "Enabled" {
			t.Errorf("unexpected Kaytus adapter: fw=%q max=%q state=%q", got.FirmwareVersion, got.MaxLinkSpeed, got.State)
		}
		if got.SlotNumber == nil || *got.SlotNumber != 158 || len(got.OEMNetworkPorts) != 2 {
			t.Errorf("unexpected slot/ports: slot=%v ports=%v", got.SlotNumber, got.OEMNetworkPorts)
		}
	})

	t.Run("nil and invalid", func(t *testing.T) {
		if _, err := FromNetworkAdapter(nil); err == nil {
			t.Fatal("expected error for nil NetworkAdapter")
		}
		if _, err := FromNetworkAdapter(&schemas.NetworkAdapter{OEM: json.RawMessage(`{bad`)}); err == nil {
			t.Fatal("expected error for invalid OEM JSON")
		}
	})
}
