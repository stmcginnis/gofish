//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"errors"

	"github.com/stmcginnis/gofish/schemas"
)

// FanSummary holds the M6 thermal fan summary block.
type FanSummary struct {
	Count int `json:"Count"`
}

// FanTemperature holds an entry from the OEM FanTemperature sensor table.
type FanTemperature struct {
	SensorIndex int `json:"SensorIndex"`
	Temperature int `json:"Temperature"`
}

// InletTempDuty maps an inlet temperature threshold to a fan duty percentage.
type InletTempDuty struct {
	Duty int `json:"duty"`
	Temp int `json:"temp"`
}

// SmartCooling holds OEM smart cooling target parameters.
type SmartCooling struct {
	CPUMarginTarget int             `json:"CPUMarginTarget"`
	CPUTarget       int             `json:"CPUTarget"`
	CPUTjmax        int             `json:"CPUTjmax"`
	CoolingMode     string          `json:"CoolingMode"`
	SmartCooling    string          `json:"SmartCooling"`
	InletTempDuty   []InletTempDuty `json:"InletTempDuty"`
}

// Thermal extends schemas.Thermal with Inspur/Kaytus OEM fields and OEM-extended fans.
type Thermal struct {
	schemas.Thermal

	Fans []Fan

	OEMODataType   string
	TempStatus     string
	FanSummary     *FanSummary
	FanControlMode string
	FanTemperature []FanTemperature
	SmartCooling   *SmartCooling
}

// Update commits updates to this object's properties to the running system.
// Fans hides the writable Fans of the embedded schemas.Thermal, so its standard
// fields are copied back before the comparison. Without any fans the embedded
// slice is left alone, because nil and empty slices compare as different.
func (t *Thermal) Update() error {
	if len(t.Fans) > 0 || len(t.Thermal.Fans) > 0 {
		fans := make([]schemas.ThermalFan, 0, len(t.Fans))
		for i := range t.Fans {
			fans = append(fans, t.Fans[i].ThermalFan)
		}
		t.Thermal.Fans = fans
	}

	return t.Thermal.Update()
}

// Fan extends schemas.ThermalFan with Inspur/Kaytus OEM fields.
type Fan struct {
	schemas.ThermalFan

	OEMODataType   string
	ControlMode    string
	SpeedRatio     int
	SpeedRatioUnit string
	SlotNumber     *int
	FanIndex       *int
}

// FromThermal converts a standard Thermal object to the OEM implementation.
func FromThermal(thermal *schemas.Thermal) (*Thermal, error) {
	if thermal == nil {
		return nil, errors.New("thermal cannot be nil")
	}

	out := Thermal{
		Thermal: *thermal,
	}

	var oem struct {
		ODataType      string           `json:"@odata.type"`
		TempStatus     string           `json:"TempStatus"`
		FanSummary     *FanSummary      `json:"FanSummary"`
		FanControlMode string           `json:"FanControlMode"`
		FanTemperature []FanTemperature `json:"FanTemperature"`
		SmartCooling   *SmartCooling    `json:"SmartCooling"`
	}

	if err := unmarshalPublicOEM(thermal.OEM, &oem); err != nil {
		return nil, err
	}

	out.OEMODataType = oem.ODataType
	out.TempStatus = oem.TempStatus
	out.FanSummary = oem.FanSummary
	out.FanControlMode = oem.FanControlMode
	out.FanTemperature = oem.FanTemperature
	out.SmartCooling = oem.SmartCooling

	out.Fans = make([]Fan, 0, len(thermal.Fans))
	for i := range thermal.Fans {
		fan, err := FromFan(&thermal.Fans[i])
		if err != nil {
			return nil, err
		}
		out.Fans = append(out.Fans, *fan)
	}

	out.SetClient(thermal.GetClient())
	return &out, nil
}

// FromFan converts a standard ThermalFan object to the OEM implementation.
func FromFan(fan *schemas.ThermalFan) (*Fan, error) {
	if fan == nil {
		return nil, errors.New("fan cannot be nil")
	}

	out := Fan{
		ThermalFan: *fan,
	}

	var oem struct {
		ODataType      string `json:"@odata.type"`
		ControlMode    string `json:"ControlMode"`
		SpeedRatio     int    `json:"SpeedRatio"`
		SpeedRatioUnit string `json:"SpeedRatioUnit"`
		SlotNumber     *int   `json:"SlotNumber"`
		FanIndex       *int   `json:"FanIndex"`
	}

	if err := unmarshalPublicOEM(fan.OEM, &oem); err != nil {
		return nil, err
	}

	out.OEMODataType = oem.ODataType
	out.ControlMode = oem.ControlMode
	out.SpeedRatio = oem.SpeedRatio
	out.SpeedRatioUnit = oem.SpeedRatioUnit
	out.SlotNumber = oem.SlotNumber
	out.FanIndex = oem.FanIndex

	out.SetClient(fan.GetClient())
	return &out, nil
}
