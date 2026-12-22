//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"encoding/json"
	"testing"

	"github.com/stmcginnis/gofish/schemas"
)

// Inspur NF5180M6 Chassis payload (sanitized).
const m6ChassisBody = `{
	"@odata.id": "/redfish/v1/Chassis/1",
	"@odata.type": "#Chassis.v1_15_0.Chassis",
	"Id": "1",
	"Name": "Computer System Chassis",
	"Oem": {
	"Public": {
		"DeviceMaxNum": {
			"MemoryNum": 32,
			"PCIeNum": 48,
			"CPUNum": 2,
			"DiskNum": 10,
			"PowerSupplyNum": 2,
			"FanNum": 16
		},
		"Mainboard": {
			"BoardName": "NF5180M6",
			"SerialNumber": "FAKESERIAL-M6-0002",
			"Manufacturer": "Inspur"
		},
		"ThresholdSensors": {"@odata.id": "/redfish/v1/Chassis/1/ThresholdSensors"},
		"DiscreteSensors": {"@odata.id": "/redfish/v1/Chassis/1/DiscreteSensors"},
		"Boards": {"@odata.id": "/redfish/v1/Chassis/1/Boards"}
	}
	}
}`

// Inspur NF5280-M7 Chassis payload (sanitized).
const m7ChassisBody = `{
	"@odata.id": "/redfish/v1/Chassis/1",
	"@odata.type": "#Chassis.v1_15_0.Chassis",
	"Id": "1",
	"Name": "Computer System Chassis",
	"Oem": {
	"Public": {
		"@odata.type": "#PublicChassis.v1_0_0.PublicChassis",
		"DeviceMaxNum": {
			"MemoryNum": 32,
			"CPUNum": 2,
			"PowerSupplyNum": 2,
			"FanNum": 6
		},
		"Mainboard": {
			"BoardName": "NF5280-M7-A0-R0-00",
			"Manufacturer": "Inspur",
			"SerialNumber": "FAKESERIAL-M7-0001"
		}
	}
	}
}`

// Kaytus KR1280 Chassis payload (sanitized).
const kaytusChassisBody = `{
	"@odata.id": "/redfish/v1/Chassis/1",
	"@odata.type": "#Chassis.v1_15_0.Chassis",
	"Id": "1",
	"Name": "Computer System Chassis",
	"Oem": {
	"Public": {
		"@odata.type": "#OemChassis.Public",
		"Backplanes": {"@odata.id": "/redfish/v1/Chassis/1/Backplanes"},
		"BiosPostComplete": "Standby",
		"Boards": {"@odata.id": "/redfish/v1/Chassis/1/Boards"},
		"DIMMBackplanes": {"@odata.id": "/redfish/v1/Chassis/1/DIMMBackplanes"},
		"DeviceMaxNum": {
			"BiosNum": 2,
			"CPUNum": 2,
			"FanNum": 8,
			"MemoryNum": 32,
			"NicNum": 2,
			"PowerSupplyNum": 2
		},
		"DevicePresentNumber": {
			"CPU": 2,
			"EthernetInterface": 1,
			"Fan": 8,
			"Memory": 16,
			"PCIeDevice": 2,
			"PowerSupply": 2
		},
		"DiscreteSensors": {"@odata.id": "/redfish/v1/Chassis/1/DiscreteSensors"},
		"Intrusion": false,
		"PowerButtonControl": {
			"PowerOffMode": "Disabled",
			"PowerOnMode": "Disabled"
		},
		"SNIC_Power": "Off",
		"ThresholdSensors": {"@odata.id": "/redfish/v1/Chassis/1/ThresholdSensors"}
	}
	}
}`

func TestFromChassisM6(t *testing.T) {
	var c schemas.Chassis
	if err := json.Unmarshal([]byte(m6ChassisBody), &c); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got, err := FromChassis(&c)
	if err != nil {
		t.Fatalf("FromChassis: %v", err)
	}
	if got.DeviceMaxNum.MemoryNum != 32 || got.DeviceMaxNum.PCIeNum != 48 || got.DeviceMaxNum.DiskNum != 10 {
		t.Errorf("unexpected DeviceMaxNum: %+v", got.DeviceMaxNum)
	}
	if got.Mainboard == nil || got.Mainboard.BoardName != "NF5180M6" || got.Mainboard.SerialNumber != "FAKESERIAL-M6-0002" {
		t.Errorf("unexpected Mainboard: %+v", got.Mainboard)
	}
	if got.ThresholdSensors != "/redfish/v1/Chassis/1/ThresholdSensors" || got.Boards != "/redfish/v1/Chassis/1/Boards" {
		t.Errorf("unexpected links: threshold=%q boards=%q", got.ThresholdSensors, got.Boards)
	}
}

func TestFromChassisM7(t *testing.T) {
	var c schemas.Chassis
	if err := json.Unmarshal([]byte(m7ChassisBody), &c); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got, err := FromChassis(&c)
	if err != nil {
		t.Fatalf("FromChassis: %v", err)
	}
	if got.Mainboard == nil || got.Mainboard.BoardName != "NF5280-M7-A0-R0-00" {
		t.Errorf("unexpected Mainboard: %+v", got.Mainboard)
	}
	if got.DeviceMaxNum.FanNum != 6 {
		t.Errorf("got FanNum=%d, want 6", got.DeviceMaxNum.FanNum)
	}
}

func TestFromChassisKaytus(t *testing.T) {
	var c schemas.Chassis
	if err := json.Unmarshal([]byte(kaytusChassisBody), &c); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got, err := FromChassis(&c)
	if err != nil {
		t.Fatalf("FromChassis: %v", err)
	}
	if got.DevicePresentNumber["Memory"] != 16 || got.DevicePresentNumber["CPU"] != 2 {
		t.Errorf("unexpected DevicePresentNumber: %+v", got.DevicePresentNumber)
	}
	if got.BiosPostComplete != "Standby" || got.SNICPower != "Off" {
		t.Errorf("unexpected fields: bios=%q snic=%q", got.BiosPostComplete, got.SNICPower)
	}
	if got.Intrusion == nil || *got.Intrusion {
		t.Errorf("expected Intrusion=false, got %v", got.Intrusion)
	}
	if got.PowerButtonControl == nil || got.PowerButtonControl.PowerOffMode != "Disabled" {
		t.Errorf("unexpected PowerButtonControl: %+v", got.PowerButtonControl)
	}
	if got.Backplanes != "/redfish/v1/Chassis/1/Backplanes" || got.DIMMBackplanes != "/redfish/v1/Chassis/1/DIMMBackplanes" {
		t.Errorf("unexpected backplane links: %q %q", got.Backplanes, got.DIMMBackplanes)
	}
}

func TestFromChassisEdgeCases(t *testing.T) {
	if _, err := FromChassis(nil); err == nil {
		t.Fatal("expected error for nil Chassis")
	}
	got, err := FromChassis(&schemas.Chassis{})
	if err != nil {
		t.Fatalf("unexpected error for empty OEM: %v", err)
	}
	if got.Mainboard != nil {
		t.Errorf("expected nil Mainboard, got %+v", got.Mainboard)
	}
	if _, err := FromChassis(&schemas.Chassis{OEM: json.RawMessage(`{bad`)}); err == nil {
		t.Fatal("expected error for invalid OEM JSON")
	}
}
