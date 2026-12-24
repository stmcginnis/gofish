//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"errors"

	"github.com/stmcginnis/gofish/schemas"
)

// RaidPartVersion holds RAID controller firmware component versions on Inspur M6.
type RaidPartVersion struct {
	OptionROM    string `json:"OptionROM"`
	Loader       string `json:"Loader"`
	LegacyBIOS   string `json:"LegacyBIOS"`
	Package      string `json:"Package"`
	ChipRevision string `json:"ChipRevision"`
}

// MaxRateParam holds RAID controller link width metadata.
type MaxRateParam struct {
	MaxWidth string `json:"MaxWidth"`
}

// StorageControllerLink holds OEM drive and volume references on a storage controller.
type StorageControllerLink struct {
	StorageDrives         []string `json:"StorageDrives"`
	StorageDrivesLocation []string `json:"StorageDrivesLocation"`
	StorageVolumes        []string `json:"StorageVolumes"`
}

// Storage extends schemas.Storage with OEM-extended storage controllers.
type Storage struct {
	schemas.Storage

	StorageControllers []StorageController
}

// StorageController extends schemas.StorageController with Inspur/Kaytus OEM fields.
type StorageController struct {
	schemas.StorageController

	OEMODataType            string
	RaidPartVersion         *RaidPartVersion
	MaxRateParam            *MaxRateParam
	JBOD                    *string
	BBUType                 *string
	BBUStatus               *string
	BBUPresent              *bool
	BBUState                string
	Bdf                     string
	ControllerMode          string
	OEMDescription          string
	HardwareRevision        string
	JBODConfig              string
	LDOptimalCount          int
	PDOptimalCount          int
	MemorySizeMB            int
	MemoryUnCorrectErrCount int
	StripMaxSize            int
	StripMinSize            int
	PCIDeviceID             string
	PCISubDeviceID          string
	PCISubVendorID          string
	PCIVendorID             string
	PackageVersion          string
	RaidType                string
	SASAddress              string
	WWN                     string
	Link                    *StorageControllerLink
}

// FromStorage converts a standard Storage object to the OEM implementation.
func FromStorage(storage *schemas.Storage) (*Storage, error) {
	if storage == nil {
		return nil, errors.New("storage cannot be nil")
	}

	// Inspur and Kaytus BMCs implement Storage v1.10.0 and populate StorageControllers.
	controllers := storage.StorageControllers //nolint:staticcheck
	out := Storage{
		Storage:            *storage,
		StorageControllers: make([]StorageController, 0, len(controllers)),
	}

	for i := range controllers {
		ctrl, err := FromStorageController(&controllers[i])
		if err != nil {
			return nil, err
		}
		out.StorageControllers = append(out.StorageControllers, *ctrl)
	}

	out.SetClient(storage.GetClient())
	return &out, nil
}

// FromStorageController converts a standard StorageController object to the OEM implementation.
func FromStorageController(sc *schemas.StorageController) (*StorageController, error) {
	if sc == nil {
		return nil, errors.New("storage controller cannot be nil")
	}

	out := StorageController{
		StorageController: *sc,
	}

	var oem struct {
		ODataType               string                 `json:"@odata.type"`
		RaidPartVersion         *RaidPartVersion       `json:"RaidPartVersion"`
		MaxRateParam            *MaxRateParam          `json:"MaxRateParam"`
		JBOD                    *string                `json:"JBOD"`
		BBUType                 *string                `json:"BBUType"`
		BBUStatus               *string                `json:"BBUStatus"`
		BBUPresent              *bool                  `json:"BBUPresent"`
		BBUState                string                 `json:"BBUState"`
		Bdf                     string                 `json:"Bdf"`
		ControllerMode          string                 `json:"ControllerMode"`
		Description             string                 `json:"Description"`
		HardwareRevision        string                 `json:"HardwareRevision"`
		JBODConfig              string                 `json:"JBODConfig"`
		LDOptimalCount          int                    `json:"LDOptimalCount"`
		PDOptimalCount          int                    `json:"PDOptimalCount"`
		MemorySizeMB            int                    `json:"MemorySizeMB"`
		MemoryUnCorrectErrCount int                    `json:"MemoryUnCorrectErrCount"`
		StripMaxSize            int                    `json:"StripMaxSize"`
		StripMinSize            int                    `json:"StripMinSize"`
		PCIDeviceID             string                 `json:"PCIDeviceID"`
		PCISubDeviceID          string                 `json:"PCISubDeviceID"`
		PCISubVendorID          string                 `json:"PCISubVendorID"`
		PCIVendorID             string                 `json:"PCIVendorID"`
		PackageVersion          string                 `json:"PackageVersion"`
		RaidType                string                 `json:"RaidType"`
		SASAddress              string                 `json:"SASAddress"`
		WWN                     string                 `json:"WWN"`
		Link                    *StorageControllerLink `json:"Link"`
	}

	if err := unmarshalPublicOEM(sc.OEM, &oem); err != nil {
		return nil, err
	}

	out.OEMODataType = oem.ODataType
	out.RaidPartVersion = oem.RaidPartVersion
	out.MaxRateParam = oem.MaxRateParam
	out.JBOD = oem.JBOD
	out.BBUType = oem.BBUType
	out.BBUStatus = oem.BBUStatus
	out.BBUPresent = oem.BBUPresent
	out.BBUState = oem.BBUState
	out.Bdf = oem.Bdf
	out.ControllerMode = oem.ControllerMode
	out.OEMDescription = oem.Description
	out.HardwareRevision = oem.HardwareRevision
	out.JBODConfig = oem.JBODConfig
	out.LDOptimalCount = oem.LDOptimalCount
	out.PDOptimalCount = oem.PDOptimalCount
	out.MemorySizeMB = oem.MemorySizeMB
	out.MemoryUnCorrectErrCount = oem.MemoryUnCorrectErrCount
	out.StripMaxSize = oem.StripMaxSize
	out.StripMinSize = oem.StripMinSize
	out.PCIDeviceID = oem.PCIDeviceID
	out.PCISubDeviceID = oem.PCISubDeviceID
	out.PCISubVendorID = oem.PCISubVendorID
	out.PCIVendorID = oem.PCIVendorID
	out.PackageVersion = oem.PackageVersion
	out.RaidType = oem.RaidType
	out.SASAddress = oem.SASAddress
	out.WWN = oem.WWN
	out.Link = oem.Link

	out.SetClient(sc.GetClient())
	return &out, nil
}
