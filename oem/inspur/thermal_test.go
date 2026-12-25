//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stmcginnis/gofish/schemas"
)

// Inspur NF5180M6 Thermal payload (sanitized).
const m6ThermalBody = `{
	"@odata.id": "/redfish/v1/Chassis/1/Thermal",
	"@odata.type": "#Thermal.v1_6_0.Thermal",
	"Id": "Thermal",
	"Name": "Thermal",
	"Oem": {
	"Public": {
		"TempStatus": "NA",
		"FanSummary": {"Count": 16}
	}
	},
	"Fans": [
	{
		"@odata.id": "/redfish/v1/Chassis/1/Thermal#/Fans/0",
		"MemberId": "0",
		"Name": "FAN0",
		"Oem": {
			"Public": {
				"ControlMode": "Auto",
				"SpeedRatio": 41,
				"SlotNumber": 0
			}
		}
	}
	]
}`

// Inspur NF5280-M7 Thermal payload (sanitized).
const m7ThermalBody = `{
	"@odata.id": "/redfish/v1/Chassis/1/Thermal",
	"@odata.type": "#Thermal.v1_6_0.Thermal",
	"Id": "Thermal",
	"Name": "Thermal",
	"Oem": {
	"Public": {
		"@odata.type": "#PublicThermal.v1_0_0.PublicThermal",
		"FanControlMode": "Auto"
	}
	},
	"Fans": [
	{
		"@odata.id": "/redfish/v1/Chassis/1/Thermal#/Fans/0",
		"MemberId": "0",
		"Name": "FAN0",
		"Oem": {
			"Public": {
				"@odata.type": "#PublicThermal.v1_0_0.Fan",
				"SpeedRatio": 31,
				"SpeedRatioUnit": "percent",
				"FanIndex": 0
			}
		}
	}
	]
}`

// Kaytus KR1280 Thermal payload (sanitized).
const kaytusThermalBody = `{
	"@odata.id": "/redfish/v1/Chassis/1/Thermal",
	"@odata.type": "#Thermal.v1_6_0.Thermal",
	"Id": "Thermal",
	"Name": "Thermal",
	"Oem": {
	"Public": {
		"@odata.type": "#PublicThermal.v1_0_0.PublicThermal",
		"FanControlMode": "Auto",
		"FanTemperature": [
			{"SensorIndex": 0, "Temperature": 28},
			{"SensorIndex": 1, "Temperature": 26}
		],
		"SmartCooling": {
			"CPUMarginTarget": 25,
			"CPUTarget": 81,
			"CPUTjmax": 106,
			"CoolingMode": "Balance",
			"InletTempDuty": [
				{"duty": 40, "temp": 20},
				{"duty": 60, "temp": 25}
			],
			"SmartCooling": "Balance"
		}
	}
	},
	"Fans": [
	{
		"@odata.id": "/redfish/v1/Chassis/1/Thermal#/Fans/0",
		"MemberId": "0",
		"Name": "FAN0",
		"Oem": {
			"Public": {
				"@odata.type": "#PublicThermal.v1_0_0.Fan",
				"FanIndex": 0,
				"SpeedRatio": 51,
				"SpeedRatioUnit": "Percent"
			}
		}
	}
	]
}`

func TestFromThermalM6(t *testing.T) {
	var th schemas.Thermal
	if err := json.Unmarshal([]byte(m6ThermalBody), &th); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got, err := FromThermal(&th)
	if err != nil {
		t.Fatalf("FromThermal: %v", err)
	}
	if got.TempStatus != "NA" || got.FanSummary == nil || got.FanSummary.Count != 16 {
		t.Errorf("unexpected M6 thermal: status=%q summary=%+v", got.TempStatus, got.FanSummary)
	}
	if len(got.Fans) != 1 {
		t.Fatalf("expected 1 fan, got %d", len(got.Fans))
	}
	fan := got.Fans[0]
	if fan.ControlMode != "Auto" || fan.SpeedRatio != 41 || fan.SlotNumber == nil || *fan.SlotNumber != 0 {
		t.Errorf("unexpected M6 fan: %+v", fan)
	}
}

func TestFromThermalM7(t *testing.T) {
	var th schemas.Thermal
	if err := json.Unmarshal([]byte(m7ThermalBody), &th); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got, err := FromThermal(&th)
	if err != nil {
		t.Fatalf("FromThermal: %v", err)
	}
	if got.FanControlMode != "Auto" {
		t.Errorf("got FanControlMode=%q, want Auto", got.FanControlMode)
	}
	fan := got.Fans[0]
	if fan.SpeedRatio != 31 || fan.SpeedRatioUnit != "percent" || fan.FanIndex == nil || *fan.FanIndex != 0 {
		t.Errorf("unexpected M7 fan: %+v", fan)
	}
}

func TestFromThermalKaytus(t *testing.T) {
	var th schemas.Thermal
	if err := json.Unmarshal([]byte(kaytusThermalBody), &th); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got, err := FromThermal(&th)
	if err != nil {
		t.Fatalf("FromThermal: %v", err)
	}
	if len(got.FanTemperature) != 2 || got.FanTemperature[0].Temperature != 28 {
		t.Errorf("unexpected FanTemperature: %+v", got.FanTemperature)
	}
	if got.SmartCooling == nil || got.SmartCooling.CPUTarget != 81 || len(got.SmartCooling.InletTempDuty) != 2 {
		t.Errorf("unexpected SmartCooling: %+v", got.SmartCooling)
	}
	fan := got.Fans[0]
	if fan.SpeedRatio != 51 || fan.SpeedRatioUnit != "Percent" {
		t.Errorf("unexpected Kaytus fan: %+v", fan)
	}
}

// TestThermalUpdateFans checks that a change to a wrapped fan is sent, and that
// nothing is sent when no fan changed.
func TestThermalUpdateFans(t *testing.T) {
	load := func(t *testing.T, body string) (*Thermal, *schemas.TestClient) {
		t.Helper()
		var th schemas.Thermal
		if err := json.Unmarshal([]byte(body), &th); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		client := &schemas.TestClient{}
		th.SetClient(client)
		got, err := FromThermal(&th)
		if err != nil {
			t.Fatalf("FromThermal: %v", err)
		}
		return got, client
	}

	t.Run("changed fan", func(t *testing.T) {
		got, client := load(t, m6ThermalBody)
		got.Fans[0].IndicatorLED = schemas.LitIndicatorLED
		if err := got.Update(); err != nil {
			t.Fatalf("Update: %v", err)
		}
		calls := client.CapturedCalls()
		if len(calls) != 1 || calls[0].Action != http.MethodPatch || calls[0].URL != "/redfish/v1/Chassis/1/Thermal" {
			t.Fatalf("expected one PATCH of the Thermal resource, got %+v", calls)
		}
		if !strings.Contains(calls[0].Payload, "Fans") || !strings.Contains(calls[0].Payload, "IndicatorLED:Lit") {
			t.Errorf("payload does not have the change: %s", calls[0].Payload)
		}
	})

	for name, body := range map[string]string{
		"unchanged fans": m6ThermalBody,
		"no fans":        `{"@odata.id": "/redfish/v1/Chassis/1/Thermal"}`,
		"empty fans":     `{"@odata.id": "/redfish/v1/Chassis/1/Thermal", "Fans": []}`,
	} {
		t.Run(name, func(t *testing.T) {
			got, client := load(t, body)
			if err := got.Update(); err != nil {
				t.Fatalf("Update: %v", err)
			}
			if calls := client.CapturedCalls(); len(calls) != 0 {
				t.Errorf("expected no calls, got %+v", calls)
			}
		})
	}
}

func TestFromThermalEdgeCases(t *testing.T) {
	if _, err := FromThermal(nil); err == nil {
		t.Fatal("expected error for nil Thermal")
	}
	if _, err := FromFan(nil); err == nil {
		t.Fatal("expected error for nil Fan")
	}
	if _, err := FromThermal(&schemas.Thermal{OEM: json.RawMessage(`{bad`)}); err == nil {
		t.Fatal("expected error for invalid Thermal OEM")
	}
	if _, err := FromFan(&schemas.ThermalFan{OEM: json.RawMessage(`{bad`)}); err == nil {
		t.Fatal("expected error for invalid Fan OEM")
	}
}
