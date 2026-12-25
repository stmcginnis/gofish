//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"encoding/json"
	"testing"

	"github.com/stmcginnis/gofish/schemas"
)

// Inspur NF5280-M7 Memory payload (sanitized).
const m7MemoryBody = `{
	"@odata.id": "/redfish/v1/Systems/1/Memory/CPU0_C0D0",
	"@odata.type": "#Memory.v1_11_0.Memory",
	"Id": "CPU0_C0D0",
	"Name": "CPU0_C0D0",
	"Oem": {
		"Public": {
			"@odata.type": "#PublicComputerSystem.v1_0_0.Memory",
			"AssetTag": "FAKEASSET-M7-0001",
			"voltage": 1100
		}
	}
}`

// Kaytus KR1280 Memory payload (sanitized).
const kaytusMemoryBody = `{
	"@odata.id": "/redfish/v1/Systems/1/Memory/CPU0_C0D0",
	"@odata.type": "#Memory.v1_11_0.Memory",
	"Id": "CPU0_C0D0",
	"Name": "CPU0_C0D0",
	"Oem": {
		"Public": {
			"@odata.type": "#OemMemory.Public",
			"AssetTag": "FAKEASSET-KR1280-0001",
			"CertifyResult": 0,
			"CertifyState": "Illegal",
			"Technology": "Synchronous Registered (Buffered)",
			"Voltage": 1100
		}
	}
}`

func TestFromMemory(t *testing.T) {
	t.Run("M7", func(t *testing.T) {
		var m schemas.Memory
		if err := json.Unmarshal([]byte(m7MemoryBody), &m); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		got, err := FromMemory(&m)
		if err != nil {
			t.Fatalf("FromMemory: %v", err)
		}
		if got.AssetTag != "FAKEASSET-M7-0001" || got.Voltage == nil || *got.Voltage != 1100 {
			t.Errorf("unexpected M7 memory: tag=%q volt=%v", got.AssetTag, got.Voltage)
		}
	})

	t.Run("Kaytus", func(t *testing.T) {
		var m schemas.Memory
		if err := json.Unmarshal([]byte(kaytusMemoryBody), &m); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		got, err := FromMemory(&m)
		if err != nil {
			t.Fatalf("FromMemory: %v", err)
		}
		if got.AssetTag != "FAKEASSET-KR1280-0001" || got.Voltage == nil || *got.Voltage != 1100 {
			t.Errorf("unexpected Kaytus memory: tag=%q volt=%v", got.AssetTag, got.Voltage)
		}
		if got.CertifyResult == nil || *got.CertifyResult != 0 || got.CertifyState != "Illegal" || got.Technology != "Synchronous Registered (Buffered)" {
			t.Errorf("unexpected certify/tech fields: res=%v state=%q tech=%q", got.CertifyResult, got.CertifyState, got.Technology)
		}
	})

	t.Run("nil and empty", func(t *testing.T) {
		if _, err := FromMemory(nil); err == nil {
			t.Fatal("expected error for nil Memory")
		}
		got, err := FromMemory(&schemas.Memory{})
		if err != nil {
			t.Fatalf("unexpected error for empty OEM: %v", err)
		}
		if got.AssetTag != "" || got.Voltage != nil {
			t.Errorf("expected zero values, got tag=%q volt=%v", got.AssetTag, got.Voltage)
		}
		if _, err := FromMemory(&schemas.Memory{OEM: json.RawMessage(`{bad`)}); err == nil {
			t.Fatal("expected error for invalid OEM JSON")
		}
	})
}
