//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"errors"

	"github.com/stmcginnis/gofish/schemas"
)

// DeviceMaxNum reports the maximum supported hardware slot counts for a chassis.
type DeviceMaxNum struct {
	MemoryNum      int `json:"MemoryNum"`
	PCIeNum        int `json:"PCIeNum"`
	CPUNum         int `json:"CPUNum"`
	DiskNum        int `json:"DiskNum"`
	PowerSupplyNum int `json:"PowerSupplyNum"`
	FanNum         int `json:"FanNum"`
	BiosNum        int `json:"BiosNum"`
	NicNum         int `json:"NicNum"`
}

// Mainboard holds chassis mainboard identification reported by Inspur BMCs.
type Mainboard struct {
	BoardName    string `json:"BoardName"`
	SerialNumber string `json:"SerialNumber"`
	Manufacturer string `json:"Manufacturer"`
}

// PowerButtonControl holds front-panel power button control modes.
type PowerButtonControl struct {
	PowerOffMode string `json:"PowerOffMode"`
	PowerOnMode  string `json:"PowerOnMode"`
}

// Chassis extends schemas.Chassis with Inspur/Kaytus OEM fields.
type Chassis struct {
	schemas.Chassis

	OEMODataType        string
	DeviceMaxNum        DeviceMaxNum
	DevicePresentNumber map[string]int
	Mainboard           *Mainboard
	BiosPostComplete    string
	Intrusion           *bool
	PowerButtonControl  *PowerButtonControl
	SNICPower           string
	ThresholdSensors    string
	DiscreteSensors     string
	Boards              string
	Backplanes          string
	DIMMBackplanes      string
}

// FromChassis converts a standard Chassis object to the OEM implementation.
func FromChassis(chassis *schemas.Chassis) (*Chassis, error) {
	if chassis == nil {
		return nil, errors.New("chassis cannot be nil")
	}

	out := Chassis{
		Chassis: *chassis,
	}

	var oem struct {
		ODataType           string              `json:"@odata.type"`
		DeviceMaxNum        DeviceMaxNum        `json:"DeviceMaxNum"`
		DevicePresentNumber map[string]int      `json:"DevicePresentNumber"`
		Mainboard           *Mainboard          `json:"Mainboard"`
		BiosPostComplete    string              `json:"BiosPostComplete"`
		Intrusion           *bool               `json:"Intrusion"`
		PowerButtonControl  *PowerButtonControl `json:"PowerButtonControl"`
		SNICPower           string              `json:"SNIC_Power"`
		ThresholdSensors    odataLink           `json:"ThresholdSensors"`
		DiscreteSensors     odataLink           `json:"DiscreteSensors"`
		Boards              odataLink           `json:"Boards"`
		Backplanes          odataLink           `json:"Backplanes"`
		DIMMBackplanes      odataLink           `json:"DIMMBackplanes"`
	}

	if err := unmarshalPublicOEM(chassis.OEM, &oem); err != nil {
		return nil, err
	}

	out.OEMODataType = oem.ODataType
	out.DeviceMaxNum = oem.DeviceMaxNum
	out.DevicePresentNumber = oem.DevicePresentNumber
	out.Mainboard = oem.Mainboard
	out.BiosPostComplete = oem.BiosPostComplete
	out.Intrusion = oem.Intrusion
	out.PowerButtonControl = oem.PowerButtonControl
	out.SNICPower = oem.SNICPower
	out.ThresholdSensors = oem.ThresholdSensors.ODataID
	out.DiscreteSensors = oem.DiscreteSensors.ODataID
	out.Boards = oem.Boards.ODataID
	out.Backplanes = oem.Backplanes.ODataID
	out.DIMMBackplanes = oem.DIMMBackplanes.ODataID

	out.SetClient(chassis.GetClient())
	return &out, nil
}
