//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"encoding/json"
	"testing"

	"github.com/stmcginnis/gofish/schemas"
)

// Inspur NF5180M6 Storage payload (sanitized).
const m6StorageBody = `{
	"@odata.id": "/redfish/v1/Systems/1/Storage/PCIE1_RAID",
	"@odata.type": "#Storage.v1_10_0.Storage",
	"Id": "PCIE1_RAID",
	"Name": "PCIE1_RAID",
	"Oem": {},
	"StorageControllers": [
		{
			"@odata.id": "/redfish/v1/Systems/1/Storage/PCIE1_RAID#/StorageControllers/0",
			"MemberId": "0",
			"Name": "RAID Controller",
			"Oem": {
				"Public": {
					"RaidPartVersion": {
						"OptionROM": "0.0.24.1001",
						"Loader": "2.1.00.1009",
						"LegacyBIOS": "1.0.00.1031",
						"Package": "2.3.24.1002",
						"ChipRevision": "0xa1"
					},
					"MaxRateParam": {
						"MaxWidth": "Width x2"
					}
				}
			}
		}
	]
}`

// Kaytus KR1280 Storage payload (sanitized).
const kaytusStorageBody = `{
	"@odata.id": "/redfish/v1/Systems/1/Storage/CPU0_PE0_R_Slot1_RAID",
	"@odata.type": "#Storage.v1_10_0.Storage",
	"Id": "CPU0_PE0_R_Slot1_RAID",
	"Name": "CPU0_PE0_R_Slot1_RAID",
	"StorageControllers": [
		{
			"@odata.id": "/redfish/v1/Systems/1/Storage/CPU0_PE0_R_Slot1_RAID#/StorageControllers/0",
			"MemberId": "0",
			"Name": "RAID Controller",
			"Oem": {
				"Public": {
					"@odata.type": "#OemStorage.OemStorage",
					"BBUPresent": false,
					"BBUState": "Absent",
					"Bdf": "23.0.0",
					"ControllerMode": "Mixed",
					"Description": "Microsemi RAID/HBA Controller",
					"HardwareRevision": "B",
					"JBODConfig": "Disable",
					"LDOptimalCount": 1,
					"Link": {
						"StorageDrives": ["0", "1"],
						"StorageDrivesLocation": ["CN0:1:0", "CN1:1:1"],
						"StorageVolumes": ["Microsemi10"]
					},
					"MemorySizeMB": 256,
					"MemoryUnCorrectErrCount": 0,
					"PCIDeviceID": "0x028f",
					"PCISubDeviceID": "0x00a3",
					"PCISubVendorID": "0x1ff9",
					"PCIVendorID": "0x9005",
					"PDOptimalCount": 2,
					"PackageVersion": "0",
					"RaidType": "PMC",
					"SASAddress": "FAKESERIAL-KR1280-0022",
					"StripMaxSize": 1024,
					"StripMinSize": 16,
					"WWN": "FAKESERIAL-KR1280-0022"
				}
			}
		}
	]
}`

func TestFromStorage(t *testing.T) {
	t.Run("M6", func(t *testing.T) {
		var s schemas.Storage
		if err := json.Unmarshal([]byte(m6StorageBody), &s); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		got, err := FromStorage(&s)
		if err != nil {
			t.Fatalf("FromStorage: %v", err)
		}
		if len(got.StorageControllers) != 1 {
			t.Fatalf("expected 1 controller, got %d", len(got.StorageControllers))
		}
		ctrl := got.StorageControllers[0]
		if ctrl.RaidPartVersion == nil || ctrl.RaidPartVersion.OptionROM != "0.0.24.1001" || ctrl.RaidPartVersion.ChipRevision != "0xa1" {
			t.Errorf("unexpected RaidPartVersion: %+v", ctrl.RaidPartVersion)
		}
		if ctrl.MaxRateParam == nil || ctrl.MaxRateParam.MaxWidth != "Width x2" {
			t.Errorf("unexpected MaxRateParam: %+v", ctrl.MaxRateParam)
		}
	})

	t.Run("Kaytus", func(t *testing.T) {
		var s schemas.Storage
		if err := json.Unmarshal([]byte(kaytusStorageBody), &s); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		got, err := FromStorage(&s)
		if err != nil {
			t.Fatalf("FromStorage: %v", err)
		}
		ctrl := got.StorageControllers[0]
		if ctrl.BBUPresent == nil || *ctrl.BBUPresent || ctrl.BBUState != "Absent" {
			t.Errorf("unexpected BBU: present=%v state=%q", ctrl.BBUPresent, ctrl.BBUState)
		}
		if ctrl.ControllerMode != "Mixed" || ctrl.MemorySizeMB != 256 || ctrl.PCIVendorID != "0x9005" || ctrl.RaidType != "PMC" {
			t.Errorf("unexpected controller fields: %+v", ctrl)
		}
		if ctrl.Link == nil || len(ctrl.Link.StorageDrives) != 2 || len(ctrl.Link.StorageVolumes) != 1 {
			t.Errorf("unexpected controller Link: %+v", ctrl.Link)
		}
	})

	t.Run("nil and invalid", func(t *testing.T) {
		if _, err := FromStorage(nil); err == nil {
			t.Fatal("expected error for nil Storage")
		}
		if _, err := FromStorageController(nil); err == nil {
			t.Fatal("expected error for nil StorageController")
		}
		if _, err := FromStorageController(&schemas.StorageController{OEM: json.RawMessage(`{bad`)}); err == nil {
			t.Fatal("expected error for invalid StorageController OEM")
		}
	})
}
