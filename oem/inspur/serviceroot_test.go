//
// SPDX-License-Identifier: BSD-3-Clause
//

package inspur

import (
	"encoding/json"
	"testing"

	"github.com/stmcginnis/gofish"
)

// Inspur NF5180M6 ServiceRoot payload (sanitized).
const m6ServiceRootBody = `{
	"@odata.id": "/redfish/v1/",
	"@odata.type": "#ServiceRoot.v1_11_0.ServiceRoot",
	"Id": "RootService",
	"Name": "Root Service",
	"RedfishVersion": "1.11.0",
	"Oem": {
		"Public": {
			"Management IP": "192.0.2.10",
			"Manufacturer": "Inspur",
			"Model": "NF5180M6",
			"SN": "FAKESERIAL-M6-0001"
		}
	}
}`

// Inspur NF5280-M7 ServiceRoot payload (sanitized).
const m7ServiceRootBody = `{
	"@odata.id": "/redfish/v1/",
	"@odata.type": "#ServiceRoot.v1_11_0.ServiceRoot",
	"Id": "RootService",
	"Name": "Root Service",
	"RedfishVersion": "1.11.0",
	"Oem": {
		"Public": {
			"ManagementIPv4": "192.0.2.20",
			"Manufacturer": "Inspur",
			"Model": "NF5280-M7-A0-R0-00",
			"SerialNumber": "FAKESERIAL-M7-0002"
		}
	}
}`

// Kaytus KR1280 ServiceRoot payload (sanitized).
const kaytusServiceRootBody = `{
	"@odata.id": "/redfish/v1/",
	"@odata.type": "#ServiceRoot.v1_15_0.ServiceRoot",
	"Id": "RootService",
	"Name": "Root Service",
	"RedfishVersion": "1.15.0",
	"Oem": {
		"Public": {
			"@odata.type": "#OemServiceRoot.Public",
			"AlertInfo": "OK",
			"BoardId": "0x1",
			"CustomLanguage": false,
			"HostName": "FAKESERIAL-KR1280-0001",
			"Kerberos": false,
			"MACAddress": "02:00:00:00:03:01",
			"ManagementIPv4": "192.0.2.30",
			"ManagementIPv6": "fe80::200:ff:fe03:1",
			"Manufacturer": "AIVRES",
			"Model": "KR1280-X3-A0-R0-00",
			"OfficialWebsite": "https://www.kaytus.com/eportal/",
			"PFRType": false,
			"PlatformInfo": "0x01, 0x00, 0x00, 0x01, 0x08",
			"PowerStatus": "On",
			"ProcessorModel": "INTEL_Platform",
			"SerialNumber": "FAKESERIAL-KR1280-0001"
		}
	}
}`

func TestFromServiceRoot(t *testing.T) {
	t.Run("M6", func(t *testing.T) {
		var sr gofish.Service
		if err := json.Unmarshal([]byte(m6ServiceRootBody), &sr); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		got, err := FromServiceRoot(&sr)
		if err != nil {
			t.Fatalf("FromServiceRoot: %v", err)
		}
		if got.Manufacturer != "Inspur" || got.Model != "NF5180M6" {
			t.Errorf("got manufacturer=%q model=%q", got.Manufacturer, got.Model)
		}
		if got.ManagementIPv4 != "192.0.2.10" {
			t.Errorf("got ManagementIPv4=%q, want 192.0.2.10", got.ManagementIPv4)
		}
		if got.SerialNumber != "FAKESERIAL-M6-0001" {
			t.Errorf("got SerialNumber=%q, want FAKESERIAL-M6-0001", got.SerialNumber)
		}
	})

	t.Run("M7", func(t *testing.T) {
		var sr gofish.Service
		if err := json.Unmarshal([]byte(m7ServiceRootBody), &sr); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		got, err := FromServiceRoot(&sr)
		if err != nil {
			t.Fatalf("FromServiceRoot: %v", err)
		}
		if got.Manufacturer != "Inspur" || got.Model != "NF5280-M7-A0-R0-00" {
			t.Errorf("got manufacturer=%q model=%q", got.Manufacturer, got.Model)
		}
		if got.ManagementIPv4 != "192.0.2.20" || got.SerialNumber != "FAKESERIAL-M7-0002" {
			t.Errorf("got ip=%q sn=%q", got.ManagementIPv4, got.SerialNumber)
		}
	})

	t.Run("Kaytus", func(t *testing.T) {
		var sr gofish.Service
		if err := json.Unmarshal([]byte(kaytusServiceRootBody), &sr); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		got, err := FromServiceRoot(&sr)
		if err != nil {
			t.Fatalf("FromServiceRoot: %v", err)
		}
		if got.Manufacturer != "AIVRES" || got.Model != "KR1280-X3-A0-R0-00" {
			t.Errorf("got manufacturer=%q model=%q", got.Manufacturer, got.Model)
		}
		if got.BoardID != "0x1" || got.MACAddress != "02:00:00:00:03:01" || got.PowerStatus != "On" {
			t.Errorf("unexpected fields: board=%q mac=%q power=%q", got.BoardID, got.MACAddress, got.PowerStatus)
		}
		if got.ManagementIPv6 != "fe80::200:ff:fe03:1" || got.AlertInfo != "OK" {
			t.Errorf("unexpected fields: ipv6=%q alert=%q", got.ManagementIPv6, got.AlertInfo)
		}
		if got.CustomLanguage == nil || *got.CustomLanguage {
			t.Errorf("expected CustomLanguage=false, got %v", got.CustomLanguage)
		}
	})

	t.Run("nil and empty", func(t *testing.T) {
		if _, err := FromServiceRoot(nil); err == nil {
			t.Fatal("expected error for nil ServiceRoot")
		}
		got, err := FromServiceRoot(&gofish.Service{})
		if err != nil {
			t.Fatalf("unexpected error for empty OEM: %v", err)
		}
		if got.Manufacturer != "" {
			t.Errorf("expected empty Manufacturer, got %q", got.Manufacturer)
		}
		if _, err := FromServiceRoot(&gofish.Service{OEM: json.RawMessage(`{invalid`)}); err == nil {
			t.Fatal("expected error for invalid OEM JSON")
		}
	})
}
