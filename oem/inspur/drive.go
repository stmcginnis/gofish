//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"encoding/json"
	"errors"

	"github.com/stmcginnis/gofish/schemas"
)

// Drive extends schemas.Drive with Inspur/Kaytus OEM fields.
type Drive struct {
	schemas.Drive

	OEMODataType          string
	Temperature           *int
	Slot                  *int
	RaidName              string
	VolumeName            StringList
	OEMVolumes            []string
	PredictFailureAnalyze string
	MediaPatrol           string
	Configuration         string
	OEMFirmwareVersion    string
	RebuildLED            *string
	Interface             *string
	FWState               *string
	TimeLeft              *string
	CapableSpeed          string
	NegotiatedSpeed       string
	OEMLocation           string
	RawID                 string
	RawSize               string
	ConnectorIndex        *int
	LocateLED             *bool
	MediaErrCount         *int
	OtherErrCount         *int
	PreFailCount          *int
	ControllerLink        string
	SMARTInfo             string
}

// FromDrive converts a standard Drive object to the OEM implementation.
func FromDrive(drive *schemas.Drive) (*Drive, error) {
	if drive == nil {
		return nil, errors.New("drive cannot be nil")
	}

	out := Drive{
		Drive: *drive,
	}

	var oem struct {
		ODataType             string     `json:"@odata.type"`
		Temperature           *int       `json:"Temperature"`
		Slot                  *int       `json:"Slot"`
		RaidName              string     `json:"RaidName"`
		VolumeName            StringList `json:"VolumeName"`
		Volumes               []string   `json:"Volumes"`
		PredictFailureAnalyze string     `json:"PredictFailureAnalyze"`
		MediaPatrol           string     `json:"MediaPatrol"`
		Configuration         string     `json:"Configuration"`
		FirmwareVersion       string     `json:"FirmwareVersion"`
		RebuildLED            *string    `json:"RebuildLED"`
		Interface             *string    `json:"Interface"`
		FWState               *string    `json:"FWState"`
		TimeLeft              *string    `json:"TimeLeft"`
		CapableSpeed          string     `json:"CapableSpeed"`
		NegotiatedSpeed       string     `json:"NegotiatedSpeed"`
		Location              string     `json:"Location"`
		RawID                 string     `json:"RawId"`
		RawSize               string     `json:"RawSize"`
		ConnectorIndex        *int       `json:"ConnectorIndex"`
		LocateLED             *bool      `json:"LocateLED"`
		MediaErrCount         *int       `json:"MediaErrCount"`
		OtherErrCount         *int       `json:"OtherErrCount"`
		PreFailCount          *int       `json:"PreFailCount"`
		Link                  *struct {
			Controller string `json:"Controller"`
		} `json:"Link"`
	}

	if err := unmarshalPublicOEM(drive.OEM, &oem); err != nil {
		return nil, err
	}

	out.OEMODataType = oem.ODataType
	out.Temperature = oem.Temperature
	out.Slot = oem.Slot
	out.RaidName = oem.RaidName
	out.VolumeName = oem.VolumeName
	out.OEMVolumes = oem.Volumes
	out.PredictFailureAnalyze = oem.PredictFailureAnalyze
	out.MediaPatrol = oem.MediaPatrol
	out.Configuration = oem.Configuration
	out.OEMFirmwareVersion = oem.FirmwareVersion
	out.RebuildLED = oem.RebuildLED
	out.Interface = oem.Interface
	out.FWState = oem.FWState
	out.TimeLeft = oem.TimeLeft
	out.CapableSpeed = oem.CapableSpeed
	out.NegotiatedSpeed = oem.NegotiatedSpeed
	out.OEMLocation = oem.Location
	out.RawID = oem.RawID
	out.RawSize = oem.RawSize
	out.ConnectorIndex = oem.ConnectorIndex
	out.LocateLED = oem.LocateLED
	out.MediaErrCount = oem.MediaErrCount
	out.OtherErrCount = oem.OtherErrCount
	out.PreFailCount = oem.PreFailCount
	if oem.Link != nil {
		out.ControllerLink = oem.Link.Controller
	}

	if len(drive.RawData) > 0 {
		var links struct {
			Links struct {
				Oem struct {
					Public struct {
						SMARTInfo odataLink `json:"SMARTInfo"`
					} `json:"Public"`
				} `json:"Oem"`
			} `json:"Links"`
		}
		if err := json.Unmarshal(drive.RawData, &links); err != nil {
			return nil, err
		}
		out.SMARTInfo = links.Links.Oem.Public.SMARTInfo.ODataID
	}

	out.SetClient(drive.GetClient())
	return &out, nil
}
