//
// SPDX-License-Identifier: BSD-3-Clause
//

// Package inspur provides OEM Redfish extensions for the Oem.Public namespace
// exposed by Inspur (NF5180M6, NF5280-M7) and Kaytus (KR1280) BMCs.
//
// The wrapper types embed the standard type. An OEM property that shares its
// name with a standard field or method has the OEM prefix, for example
// Drive.OEMFirmwareVersion, so the standard one stays reachable. The exceptions
// are Thermal.Fans, Power.PowerSupplies and Storage.StorageControllers, which
// hold the OEM-extended version of the standard members.
package inspur
