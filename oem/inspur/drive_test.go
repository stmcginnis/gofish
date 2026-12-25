//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"encoding/json"
	"testing"

	"github.com/stmcginnis/gofish/schemas"
)

// Inspur NF5180M6 RAID Drive payload (sanitized).
const m6DriveBody = `{
	"@odata.id": "/redfish/v1/Systems/1/Storage/PCIE1_RAID/Drives/Disk_0",
	"@odata.type": "#Drive.v1_11_0.Drive",
	"Id": "Disk_0",
	"Name": "Disk_0",
	"Oem": {
	"Public": {
		"temperature": 48,
		"Slot": 0,
		"RaidName": "PCIE1_RAID",
		"Configuration": "YES",
		"FirmwareVersion": "HXTB204Q",
		"VolumeName": "Logical Disk0"
	}
	}
}`

// Inspur NF5280-M7 RAID Drive payload (sanitized).
const m7DriveBody = `{
	"@odata.id": "/redfish/v1/Chassis/1/Drives/CPU0_PE2_EG_PCIE0_RAID_Disk_0",
	"@odata.type": "#Drive.v1_11_0.Drive",
	"Id": "Disk_0",
	"Name": "Disk_0",
	"Oem": {
	"Public": {
		"@odata.type": "#PublicDrive.v1_0_0.PublicDrive",
		"VolumeName": ["LogicalDisk0"],
		"RebuildLED": null,
		"Interface": null,
		"temperature": 41,
		"Slot": 0,
		"RaidName": "CPU0_PE2_EG_PCIE0_RAID",
		"FWState": null,
		"TimeLeft": null,
		"PredictFailureAnalyze": "Normal",
		"MediaPatrol": "No Running",
		"Configuration": "YES"
	}
	}
}`

// Kaytus KR1280 RAID Drive payload (sanitized).
const kaytusDriveBody = `{
	"@odata.id": "/redfish/v1/Chassis/1/Drives/CPU0_PE0_R_Slot1_RAID_Disk_CN0:1:0",
	"@odata.type": "#Drive.v1_11_0.Drive",
	"Id": "CPU0_PE0_R_Slot1_RAID_Disk_CN0:1:0",
	"Name": "Disk_CN0:1:0",
	"Links": {
	"Oem": {
		"Public": {
			"SMARTInfo": {
				"@odata.id": "/redfish/v1/Chassis/1/Drives/CPU0_PE0_R_Slot1_RAID_Disk_CN0:1:0/Oem/Public/SMARTInfo"
			}
		}
	}
	},
	"Oem": {
	"Public": {
		"@odata.type": "#OemDrive.OemDrive",
		"CapableSpeed": "16.0GT/s",
		"ConnectorIndex": 0,
		"FWState": "Data",
		"Link": {"Controller": "1"},
		"LocateLED": false,
		"Location": "CN0:1:0",
		"MediaErrCount": 0,
		"NegotiatedSpeed": "16.0GT/s",
		"OtherErrCount": 0,
		"PreFailCount": 0,
		"RaidName": "123456789abcdef",
		"RawId": "0",
		"RawSize": "447.13 GB",
		"Slot": 0,
		"Temperature": 59,
		"TimeLeft": "100",
		"VolumeName": ["Microsemi10"],
		"Volumes": ["Microsemi10"]
	}
	}
}`

func TestFromDriveM6(t *testing.T) {
	var d schemas.Drive
	if err := json.Unmarshal([]byte(m6DriveBody), &d); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got, err := FromDrive(&d)
	if err != nil {
		t.Fatalf("FromDrive: %v", err)
	}
	if got.Temperature == nil || *got.Temperature != 48 {
		t.Errorf("got Temperature=%v, want 48", got.Temperature)
	}
	if got.RaidName != "PCIE1_RAID" || got.OEMFirmwareVersion != "HXTB204Q" {
		t.Errorf("unexpected fields: raid=%q fw=%q", got.RaidName, got.OEMFirmwareVersion)
	}
	if len(got.VolumeName) != 1 || got.VolumeName[0] != "Logical Disk0" {
		t.Errorf("got VolumeName=%v, want [Logical Disk0]", got.VolumeName)
	}
}

func TestFromDriveM7(t *testing.T) {
	var d schemas.Drive
	if err := json.Unmarshal([]byte(m7DriveBody), &d); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got, err := FromDrive(&d)
	if err != nil {
		t.Fatalf("FromDrive: %v", err)
	}
	if got.Temperature == nil || *got.Temperature != 41 {
		t.Errorf("got Temperature=%v, want 41", got.Temperature)
	}
	if got.PredictFailureAnalyze != "Normal" || got.MediaPatrol != "No Running" {
		t.Errorf("unexpected health fields: pfa=%q patrol=%q", got.PredictFailureAnalyze, got.MediaPatrol)
	}
	if len(got.VolumeName) != 1 || got.VolumeName[0] != "LogicalDisk0" {
		t.Errorf("got VolumeName=%v", got.VolumeName)
	}
}

func TestFromDriveKaytus(t *testing.T) {
	var d schemas.Drive
	if err := json.Unmarshal([]byte(kaytusDriveBody), &d); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got, err := FromDrive(&d)
	if err != nil {
		t.Fatalf("FromDrive: %v", err)
	}
	if got.Temperature == nil || *got.Temperature != 59 {
		t.Errorf("got Temperature=%v, want 59", got.Temperature)
	}
	if got.FWState == nil || *got.FWState != "Data" {
		t.Errorf("got FWState=%v, want Data", got.FWState)
	}
	if got.MediaErrCount == nil || *got.MediaErrCount != 0 || got.OtherErrCount == nil || *got.OtherErrCount != 0 || got.PreFailCount == nil || *got.PreFailCount != 0 {
		t.Errorf("unexpected error counts: media=%v other=%v prefail=%v", got.MediaErrCount, got.OtherErrCount, got.PreFailCount)
	}
	if got.SMARTInfo != "/redfish/v1/Chassis/1/Drives/CPU0_PE0_R_Slot1_RAID_Disk_CN0:1:0/Oem/Public/SMARTInfo" {
		t.Errorf("unexpected SMARTInfo link: %q", got.SMARTInfo)
	}
	if got.OEMLocation != "CN0:1:0" || len(got.OEMVolumes) != 1 || got.OEMVolumes[0] != "Microsemi10" {
		t.Errorf("unexpected fields: location=%q volumes=%v", got.OEMLocation, got.OEMVolumes)
	}
	if got.ControllerLink != "1" || got.RawSize != "447.13 GB" {
		t.Errorf("unexpected fields: controller=%q rawSize=%q", got.ControllerLink, got.RawSize)
	}
}

// TestFromDriveKeepsStandardFields checks that the standard properties stay
// readable on the wrapper when the OEM section has none of the same name.
func TestFromDriveKeepsStandardFields(t *testing.T) {
	var d schemas.Drive
	if err := json.Unmarshal([]byte(`{
		"@odata.id": "/redfish/v1/Chassis/1/Drives/Disk_0",
		"@odata.type": "#Drive.v1_17_0.Drive",
		"Id": "Disk_0",
		"FirmwareVersion": "1.2.3",
		"Oem": {"Public": {"RaidName": "RAID0", "VolumeName": ""}}
	}`), &d); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got, err := FromDrive(&d)
	if err != nil {
		t.Fatalf("FromDrive: %v", err)
	}
	if got.FirmwareVersion != "1.2.3" || got.ODataType != "#Drive.v1_17_0.Drive" {
		t.Errorf("standard fields lost: fw=%q type=%q", got.FirmwareVersion, got.ODataType)
	}
	if got.OEMFirmwareVersion != "" || got.OEMODataType != "" {
		t.Errorf("unexpected OEM fields: fw=%q type=%q", got.OEMFirmwareVersion, got.OEMODataType)
	}
	if len(got.VolumeName) != 0 {
		t.Errorf("got VolumeName=%q, want no volumes", got.VolumeName)
	}
}

func TestFromDriveEdgeCases(t *testing.T) {
	if _, err := FromDrive(nil); err == nil {
		t.Fatal("expected error for nil Drive")
	}
	got, err := FromDrive(&schemas.Drive{})
	if err != nil {
		t.Fatalf("unexpected error for empty OEM: %v", err)
	}
	if got.Temperature != nil || got.SMARTInfo != "" {
		t.Errorf("expected zero values, got temp=%v smart=%q", got.Temperature, got.SMARTInfo)
	}
	if _, err := FromDrive(&schemas.Drive{OEM: json.RawMessage(`{bad`)}); err == nil {
		t.Fatal("expected error for invalid OEM JSON")
	}
}
