//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"bytes"
	"encoding/json"
	"errors"

	"github.com/stmcginnis/gofish/schemas"
)

// Power extends schemas.Power with Inspur/Kaytus OEM fields and OEM-extended power supplies.
type Power struct {
	schemas.Power

	PowerSupplies []PowerSupply

	OEMODataType               string
	CurrentCPUPowerWatts       int
	CurrentMemoryPowerWatts    int
	CurrentFANPowerWatts       int
	TotalPower                 int
	WarningThreshold           *int
	CriticalThreshold          *int
	PowerLimitInWattsCPUMax    *int
	PowerLimitInWattsCPUMin    *int
	PowerLimitInWattsSystemMax *int
	PowerLimitInWattsSystemMin *int
	PowerLimitStatus           string
	PowerLimitValue            *int
	RedundantStatus            string
	RetainThreshold            *bool
	SDRM                       *int
	Status                     schemas.Status
}

// PowerSupply extends schemas.PowerSupply with Inspur/Kaytus OEM fields. A
// reading is nil when the BMC does not send it or sends text such as "NA".
type PowerSupply struct {
	schemas.PowerSupply

	OEMODataType             string
	SlotNumber               *int
	WorkMode                 string
	StatusWord               string
	Temperature              *float64
	InputPower               *float64
	OutputVolt               *float64
	InputCurrent             *float64
	OutputCurrent            *float64
	InputAmperage            *float64
	EnvironmentTemperature   *float64
	PrimarySideTemperature   *float64
	SecondarySideTemperature *float64
	Protocol                 string
}

// FromPower converts a standard Power object to the OEM implementation.
func FromPower(power *schemas.Power) (*Power, error) {
	if power == nil {
		return nil, errors.New("power cannot be nil")
	}

	out := Power{
		Power: *power,
	}

	var oem struct {
		ODataType                  string         `json:"@odata.type"`
		CurrentCPUPowerWatts       int            `json:"CurrentCPUPowerWatts"`
		CurrentMemoryPowerWatts    int            `json:"CurrentMemoryPowerWatts"`
		CurrentFANPowerWatts       int            `json:"CurrentFANPowerWatts"`
		TotalPower                 int            `json:"TotalPower"`
		WarningThreshold           *int           `json:"WarningThreshold"`
		CriticalThreshold          *int           `json:"CriticalThreshold"`
		PowerLimitInWattsCPUMax    *int           `json:"PowerLimitInWattsCPUMax"`
		PowerLimitInWattsCPUMin    *int           `json:"PowerLimitInWattsCPUMin"`
		PowerLimitInWattsSystemMax *int           `json:"PowerLimitInWattsSystemMax"`
		PowerLimitInWattsSystemMin *int           `json:"PowerLimitInWattsSystemMin"`
		PowerLimitStatus           string         `json:"PowerLimitStatus"`
		PowerLimitValue            *int           `json:"PowerLimitValue"`
		RedundantStatus            string         `json:"RedundantStatus"`
		RetainThreshold            *bool          `json:"RetainThreshold"`
		SDRM                       *int           `json:"SDRM"`
		Status                     schemas.Status `json:"Status"`
	}

	if err := unmarshalPublicOEM(power.OEM, &oem); err != nil {
		return nil, err
	}

	out.OEMODataType = oem.ODataType
	out.CurrentCPUPowerWatts = oem.CurrentCPUPowerWatts
	out.CurrentMemoryPowerWatts = oem.CurrentMemoryPowerWatts
	out.CurrentFANPowerWatts = oem.CurrentFANPowerWatts
	out.TotalPower = oem.TotalPower
	out.WarningThreshold = oem.WarningThreshold
	out.CriticalThreshold = oem.CriticalThreshold
	out.PowerLimitInWattsCPUMax = oem.PowerLimitInWattsCPUMax
	out.PowerLimitInWattsCPUMin = oem.PowerLimitInWattsCPUMin
	out.PowerLimitInWattsSystemMax = oem.PowerLimitInWattsSystemMax
	out.PowerLimitInWattsSystemMin = oem.PowerLimitInWattsSystemMin
	out.PowerLimitStatus = oem.PowerLimitStatus
	out.PowerLimitValue = oem.PowerLimitValue
	out.RedundantStatus = oem.RedundantStatus
	out.RetainThreshold = oem.RetainThreshold
	out.SDRM = oem.SDRM
	out.Status = oem.Status

	out.PowerSupplies = make([]PowerSupply, 0, len(power.PowerSupplies))
	for i := range power.PowerSupplies {
		psu, err := FromPowerSupply(&power.PowerSupplies[i])
		if err != nil {
			return nil, err
		}
		out.PowerSupplies = append(out.PowerSupplies, *psu)
	}

	out.SetClient(power.GetClient())
	return &out, nil
}

type powerSupplyOEMFields struct {
	ODataType                string         `json:"@odata.type"`
	SlotNumber               *int           `json:"SlotNumber"`
	WorkMode                 string         `json:"WorkMode"`
	StatusWord               string         `json:"StatusWord"`
	Temperature              optionalNumber `json:"Temperature"`
	InputPower               optionalNumber `json:"InputPower"`
	OutputVolt               optionalNumber `json:"OutputVolt"`
	InputCurrent             optionalNumber `json:"InputCurrent"`
	OutputCurrent            optionalNumber `json:"OutputCurrent"`
	InputAmperage            optionalNumber `json:"InputAmperage"`
	EnvironmentTemperature   optionalNumber `json:"EnvironmentTemperature"`
	PrimarySideTemperature   optionalNumber `json:"PrimarySideTemperature"`
	SecondarySideTemperature optionalNumber `json:"SecondarySideTemperature"`
	Protocol                 string         `json:"Protocol"`
}

// FromPowerSupply converts a standard PowerSupply object to the OEM implementation.
// Inspur M6 places most PSU fields directly under Oem and only SlotNumber under
// Oem.Public, whereas M7 and Kaytus place all fields under Oem.Public.
func FromPowerSupply(ps *schemas.PowerSupply) (*PowerSupply, error) {
	if ps == nil {
		return nil, errors.New("power supply cannot be nil")
	}

	out := PowerSupply{
		PowerSupply: *ps,
	}

	b := bytes.TrimSpace(ps.OEM)
	if len(b) > 0 && !bytes.Equal(b, []byte("null")) {
		var top struct {
			powerSupplyOEMFields
			Public json.RawMessage `json:"Public"`
		}
		if err := json.Unmarshal(b, &top); err != nil {
			return nil, err
		}

		fields := top.powerSupplyOEMFields
		pub := bytes.TrimSpace(top.Public)
		if len(pub) > 0 && !bytes.Equal(pub, []byte("null")) {
			if err := json.Unmarshal(pub, &fields); err != nil {
				return nil, err
			}
		}

		out.OEMODataType = fields.ODataType
		out.SlotNumber = fields.SlotNumber
		out.WorkMode = fields.WorkMode
		out.StatusWord = fields.StatusWord
		out.Temperature = fields.Temperature.value
		out.InputPower = fields.InputPower.value
		out.OutputVolt = fields.OutputVolt.value
		out.InputCurrent = fields.InputCurrent.value
		out.OutputCurrent = fields.OutputCurrent.value
		out.InputAmperage = fields.InputAmperage.value
		out.EnvironmentTemperature = fields.EnvironmentTemperature.value
		out.PrimarySideTemperature = fields.PrimarySideTemperature.value
		out.SecondarySideTemperature = fields.SecondarySideTemperature.value
		out.Protocol = fields.Protocol
	}

	out.SetClient(ps.GetClient())
	return &out, nil
}
