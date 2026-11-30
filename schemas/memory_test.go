//
// SPDX-License-Identifier: BSD-3-Clause
//

package schemas

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

var memoryBody = `{
		"@odata.context": "/redfish/v1/$metadata#Memory.Memory",
		"@odata.id": "/redfish/v1/Systems/System-1/Memory/NVRAM4",
		"@odata.type": "#Memory.v1_2_0.Memory",
		"Name": "Memory",
		"Id": "NVRAM4",
		"Links": {
			"Chassis": {
				"@odata.id": "/redfish/v1/Chassis/Chassis-1"
			}
		},
		"AllocationAlignmentMiB": 1024,
		"AllocationIncrementMiB": 1024,
		"AllowedSpeedsMHz": [3200],
		"Assembly": {
			"@odata.id": "/redfish/v1/Assembly/1"
		},
		"BaseModuleType": "SO_DIMM",
		"BusWidthBits": 1024,
		"CacheSizeMiB": 256,
		"CapacityMiB": 2097152,
		"ConfigurationLocked": false,
		"DataWidthBits": 256,
		"DeviceLocator": "Inside",
		"ErrorCorrection": "SingleBitECC",
		"FirmwareApiVersion": "1.0",
		"FirmwareRevision": "3",
		"IsRankSpareEnabled": false,
		"IsSpareDeviceEnabled": false,
		"Location": {
			"PartLocation": {
				"LocationType": "Slot",
				"ServiceLabel": "DIMM 5",
				"LocationOrdinalValue": 4
			}
		},
		"LogicalSizeMiB": 2097152,
		"Manufacturer": "Generic",
		"MaxTDPMilliWatts": [0],
		"MemoryDeviceType": "DDR4",
		"MemoryLocation": {
			"Channel": 1,
			"MemoryController": 2,
			"Slot": 3,
			"Socket": 4
		},
		"MemoryMedia": ["DRAM"],
		"MemoryType": "NVDIMM_N",
		"Metrics": {
			"@odata.id": "/redfish/v1/Systems/1/Memory/1/MemoryMetrics"
		},
		"OperatingMemoryModes": [
			"PMEM"
		],
		"OperatingSpeedMhz": 3200,
		"PowerManagementPolicy": {
			"AveragePowerBudgetMilliWatts": 42,
			"MaxTDPMilliWatts": 12,
			"PeakPowerBudgetMilliWatts": 84,
			"PolicyEnabled": false
		},
		"RankCount": 12,
		"SerialNumber": "TJ27JXQY",
		"SecurityCapabilities": {
			"ConfigurationLockCapable": false,
			"DataLockCapable": false,
			"MaxPassphraseCount": 2,
			"PassphraseCapable": true,
			"PassphraseLockLimit": 2
		},
		"SecurityState": "Unlocked",
		"Status": {
			"Health": "OK",
			"State": "Enabled"
		},
		"VendorID": "Generic"
	}`

var memoryBadBody = `{
		"@odata.context": "/redfish/v1/$metadata#Memory.Memory",
		"@odata.id": "/redfish/v1/Systems/System-1/Memory/NVRAM4",
		"@odata.type": "#Memory.v1_2_0.Memory",
		"Name": "Memory",
		"Id": "NVRAM4",
		"MemoryLocation": {
			"Channel": "1",
			"MemoryController": 2,
			"Slot": 3,
			"Socket": 4
		},
		"VendorID": "Inspur"
	}`

// TestMemory tests the parsing of Memory objects.
func TestMemory(t *testing.T) {
	var result Memory
	err := json.NewDecoder(strings.NewReader(memoryBody)).Decode(&result)

	if err != nil {
		t.Errorf("Error decoding JSON: %s", err)
	}

	if result.ID != "NVRAM4" {
		t.Errorf("Received invalid ID: %s", result.ID)
	}

	if result.Name != "Memory" {
		t.Errorf("Received invalid name: %s", result.Name)
	}

	if result.chassis != TestChassisPath {
		t.Errorf("Invalid chassis link: %s", result.chassis)
	}

	if result.MemoryType != NVDIMMNMemoryType {
		t.Errorf("Invalid memory type: %s", result.MemoryType)
	}

	if result.MemoryDeviceType != DDR4MemoryDeviceType {
		t.Errorf("Invalid memory device type: %s", result.MemoryDeviceType)
	}

	if result.OperatingMemoryModes[0] != PMEMOperatingMemoryModes {
		t.Errorf("Invalid operating memory mode results: %s", result.OperatingMemoryModes)
	}

	if *result.PowerManagementPolicy.AveragePowerBudgetMilliWatts != 42 {
		t.Errorf("Invalid power management policy average power budget: %d",
			result.PowerManagementPolicy.AveragePowerBudgetMilliWatts)
	}

	if result.SecurityCapabilities.DataLockCapable {
		t.Error("Security capabilities data lock capable should be false")
	}
}

// TestMemoryUpdate tests the Update call.
func TestMemoryUpdate(t *testing.T) {
	var result Memory
	err := json.NewDecoder(strings.NewReader(memoryBody)).Decode(&result)

	if err != nil {
		t.Errorf("Error decoding JSON: %s", err)
	}

	testClient := &TestClient{}
	result.SetClient(testClient)

	result.SecurityState = FrozenSecurityStates
	err = result.Update()

	if err != nil {
		t.Errorf("Error making Update call: %s", err)
	}

	calls := testClient.CapturedCalls()

	if !strings.Contains(calls[0].Payload, "SecurityState:Frozen") {
		t.Errorf("Unexpected SecurityState update payload: %s", calls[0].Payload)
	}
}

func TestBadMemory(t *testing.T) {
	var result Memory
	err := json.NewDecoder(strings.NewReader(memoryBadBody)).Decode(&result)

	if err != nil {
		t.Errorf("Error decoding JSON: %s", err)
	}

	if *result.MemoryLocation.Channel != 1 {
		t.Errorf("Invalid MemoryLocation channel conversion, expected 1, got %v", result.MemoryLocation.Channel)
	}
}

func TestMemoryLocationChannel(t *testing.T) {
	tests := []struct {
		name string
		json string
		want *int
	}{
		{
			name: "number",
			json: `{"Channel":1}`,
			want: intPtr(1),
		},
		{
			name: "string",
			json: `{"Channel":"1"}`,
			want: intPtr(1),
		},
		{
			name: "padded large integer string",
			json: `{"Channel":" 16777217 "}`,
			want: intPtr(16777217),
		},
		{
			name: "large integer number",
			json: `{"Channel":16777217}`,
			want: intPtr(16777217),
		},
		{
			name: "overflow number",
			json: `{"Channel":1e40}`,
			want: intPtr(math.MaxInt),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var loc MemoryLocation
			if err := json.Unmarshal([]byte(tt.json), &loc); err != nil {
				t.Fatalf("Failed to unmarshal: %v", err)
			}
			switch {
			case tt.want == nil && loc.Channel == nil:
			case tt.want == nil || loc.Channel == nil:
				t.Errorf("Channel = %s, want %s", formatIntPtr(loc.Channel), formatIntPtr(tt.want))
			case *loc.Channel != *tt.want:
				t.Errorf("Channel = %d, want %d", *loc.Channel, *tt.want)
			}
		})
	}
}
