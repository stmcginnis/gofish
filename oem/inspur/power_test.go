//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"encoding/json"
	"testing"

	"github.com/stmcginnis/gofish/schemas"
)

// Inspur NF5180M6 Power payload (sanitized).
// Note: M6 places most PowerSupply OEM fields directly under Oem and only SlotNumber under Oem.Public,
// and encodes several numeric values as strings.
const m6PowerBody = `{
	"@odata.id": "/redfish/v1/Chassis/1/Power",
	"@odata.type": "#Power.v1_5_4.Power",
	"Id": "Power",
	"Name": "Power",
	"Oem": {
	"Public": {
		"CurrentCPUPowerWatts": 232,
		"CurrentMemoryPowerWatts": 20,
		"CurrentFANPowerWatts": 22,
		"TotalPower": 444
	}
	},
	"PowerSupplies": [
	{
		"@odata.id": "/redfish/v1/Chassis/1/Power#/PowerSupplies/0",
		"MemberId": "0",
		"Name": "PSU0",
		"Oem": {
			"WorkMode": "Normal",
			"StatusWord": "0x0000: Normal",
			"Temperature": 54,
			"InputPower": 219,
			"OutputVolt": "12.20",
			"InputCurrent": "0.97",
			"OutputCurrent": "16.78",
			"InputAmperage": "0.97",
			"Public": {
				"SlotNumber": 0
			}
		}
	}
	]
}`

// Inspur NF5280-M7 Power payload (sanitized).
const m7PowerBody = `{
	"@odata.id": "/redfish/v1/Chassis/1/Power",
	"@odata.type": "#Power.v1_5_4.Power",
	"Id": "Power",
	"Name": "Power",
	"Oem": {
	"Public": {
		"@odata.type": "#PublicChassis.v1_0_0.Power",
		"CurrentCPUPowerWatts": 376,
		"CurrentMemoryPowerWatts": 15,
		"CurrentFANPowerWatts": 28,
		"TotalPower": 640,
		"WarningThreshold": 0,
		"CriticalThreshold": 0
	}
	},
	"PowerSupplies": [
	{
		"@odata.id": "/redfish/v1/Chassis/1/Power#/PowerSupplies/0",
		"MemberId": "0",
		"Name": "PSU0",
		"Oem": {
			"Public": {
				"@odata.type": "#PublicChassis.v1_0_0.PowerSupply",
				"WorkMode": "Normal",
				"StatusWord": "0x0000: Normal",
				"Temperature": 56,
				"InputPower": 317,
				"OutputVolt": 12.140625,
				"InputCurrent": 1.421875,
				"OutputCurrent": 23.875,
				"SlotNumber": 1
			}
		}
	}
	]
}`

// Kaytus KR1280 Power payload (sanitized).
const kaytusPowerBody = `{
	"@odata.id": "/redfish/v1/Chassis/1/Power",
	"@odata.type": "#Power.v1_5_4.Power",
	"Id": "Power",
	"Name": "Power",
	"Oem": {
	"Public": {
		"CriticalThreshold": null,
		"CurrentCPUPowerWatts": 467,
		"CurrentFANPowerWatts": 55,
		"CurrentMemoryPowerWatts": 71,
		"PowerLimitInwattsCPUMax": 700,
		"PowerLimitInwattsCPUMin": 100,
		"PowerLimitInwattsSystemMax": 2600,
		"PowerLimitInwattsSystemMin": 100,
		"PowerLimitStatus": "Disabled",
		"PowerLimitValue": 0,
		"RedundantStatus": "OK",
		"RetainThreshold": true,
		"SDRM": 16,
		"TotalPower": 725,
		"WarningThreshold": null
	}
	},
	"PowerSupplies": [
	{
		"@odata.id": "/redfish/v1/Chassis/1/Power#/PowerSupplies/0",
		"MemberId": "0",
		"Name": "PSU0",
		"Oem": {
			"Public": {
				"@odata.type": "#OemPowerSupply.Public",
				"EnvironmentTemperature": 41,
				"InputCurrent": 1.61,
				"InputPower": 370,
				"OutputCurrent": 29.03,
				"OutputVolt": 12.16,
				"PrimarySideTemperature": 51,
				"Protocol": "PMBus",
				"SecondarySideTemperature": 50,
				"SlotNumber": 0,
				"Temperature": 51,
				"WorkMode": "Normal"
			}
		}
	}
	]
}`

func TestFromPowerM6(t *testing.T) {
	var p schemas.Power
	if err := json.Unmarshal([]byte(m6PowerBody), &p); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got, err := FromPower(&p)
	if err != nil {
		t.Fatalf("FromPower: %v", err)
	}
	if got.CurrentCPUPowerWatts != 232 || got.TotalPower != 444 {
		t.Errorf("unexpected power watts: cpu=%d total=%d", got.CurrentCPUPowerWatts, got.TotalPower)
	}
	if len(got.PowerSupplies) != 1 {
		t.Fatalf("expected 1 PSU, got %d", len(got.PowerSupplies))
	}
	psu := got.PowerSupplies[0]
	if psu.WorkMode != "Normal" || psu.StatusWord != "0x0000: Normal" {
		t.Errorf("unexpected PSU status: mode=%q word=%q", psu.WorkMode, psu.StatusWord)
	}
	if psu.OutputVolt != 12.20 || psu.InputCurrent != 0.97 || psu.OutputCurrent != 16.78 || psu.Temperature != 54 {
		t.Errorf("unexpected PSU numbers: volt=%v inCur=%v outCur=%v temp=%v", psu.OutputVolt, psu.InputCurrent, psu.OutputCurrent, psu.Temperature)
	}
	if psu.SlotNumber != 0 {
		t.Errorf("got SlotNumber=%d, want 0", psu.SlotNumber)
	}
}

func TestFromPowerM7(t *testing.T) {
	var p schemas.Power
	if err := json.Unmarshal([]byte(m7PowerBody), &p); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got, err := FromPower(&p)
	if err != nil {
		t.Fatalf("FromPower: %v", err)
	}
	if got.TotalPower != 640 || got.WarningThreshold == nil || *got.WarningThreshold != 0 {
		t.Errorf("unexpected M7 power: total=%d warn=%v", got.TotalPower, got.WarningThreshold)
	}
	psu := got.PowerSupplies[0]
	if psu.OutputVolt != 12.140625 || psu.SlotNumber != 1 || psu.InputPower != 317 {
		t.Errorf("unexpected M7 PSU: volt=%v slot=%d inPow=%v", psu.OutputVolt, psu.SlotNumber, psu.InputPower)
	}
}

func TestFromPowerKaytus(t *testing.T) {
	var p schemas.Power
	if err := json.Unmarshal([]byte(kaytusPowerBody), &p); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got, err := FromPower(&p)
	if err != nil {
		t.Fatalf("FromPower: %v", err)
	}
	if got.TotalPower != 725 || got.RedundantStatus != "OK" {
		t.Errorf("unexpected Kaytus power: total=%d redundant=%q", got.TotalPower, got.RedundantStatus)
	}
	if got.PowerLimitInWattsSystemMax == nil || *got.PowerLimitInWattsSystemMax != 2600 {
		t.Errorf("unexpected SystemMax: %v", got.PowerLimitInWattsSystemMax)
	}
	if got.RetainThreshold == nil || !*got.RetainThreshold {
		t.Errorf("expected RetainThreshold=true, got %v", got.RetainThreshold)
	}
	psu := got.PowerSupplies[0]
	if psu.Protocol != "PMBus" || psu.EnvironmentTemperature != 41 || psu.PrimarySideTemperature != 51 || psu.SecondarySideTemperature != 50 {
		t.Errorf("unexpected Kaytus PSU: %+v", psu)
	}
}

func TestFromPowerEdgeCases(t *testing.T) {
	if _, err := FromPower(nil); err == nil {
		t.Fatal("expected error for nil Power")
	}
	if _, err := FromPowerSupply(nil); err == nil {
		t.Fatal("expected error for nil PowerSupply")
	}
	if _, err := FromPower(&schemas.Power{OEM: json.RawMessage(`{bad`)}); err == nil {
		t.Fatal("expected error for invalid Power OEM")
	}
	if _, err := FromPowerSupply(&schemas.PowerSupply{OEM: json.RawMessage(`{bad`)}); err == nil {
		t.Fatal("expected error for invalid PowerSupply OEM")
	}
}
