//
// SPDX-License-Identifier: BSD-3-Clause
//

package schemas

import (
	"encoding/json"
	"strings"
	"testing"
)

var ethernetInterfaceBody = `{
		"@odata.context": "/redfish/v1/$metadata#EthernetInterface.EthernetInterface",
		"@odata.id": "/redfish/v1/Systems/System-1/EthernetInterfaces/NIC-0",
		"@odata.type": "#EthernetInterface.v1_3_0.EthernetInterface",
		"AutoNeg": true,
		"Description": "Ethernet Interface",
		"FQDN": "default.local",
		"FullDuplex": true,
		"HostName": "default",
		"MaxIPv6StaticAddresses": 1,
		"IPv4Addresses": [
			{
				"Address": "172.16.3.39",
				"AddressOrigin": "IPv4LinkLocal",
				"Gateway": "0.0.0.0",
				"SubnetMask": "255.255.0.0"
			}
		],
		"IPv6AddressPolicyTable": [
			{
				"Prefix": "::1/128",
				"Precedence": 50,
				"Label": 0
			}
		],
		"IPv4StaticAddresses": [
			{
				"Address": "169.254.3.254",
				"SubnetMask": "255.255.255.0",
				"Gateway": "169.254.3.254"
			}
		],
		"IPv6StaticAddresses": [
			{
				"Address": "",
				"PrefixLength": 0
			},
			{
				"Address": "::",
				"PrefixLength": 64
			},
			{
				"Address": "::",
				"PrefixLength": 64
			},
			{
				"Address": "::",
				"PrefixLength": 64
			},
			{
				"Address": "::",
				"PrefixLength": 64
			}
		],
		"Id": "NIC-0",
		"InterfaceEnabled": true,
		"LinkStatus": "LinkUp",
		"Links": {
			"Chassis": {
				"@odata.id": "/redfish/v1/Chassis/Chassis-1"
			}
		},
		"MACAddress": "f6:a9:26:e3:e6:32",
		"MTUSize": 1500,
		"Name": "Ethernet Interface",
		"NameServers": [
			"8.8.8.8"
		],
		"PermanentMACAddress": "f6:a9:26:e3:e6:32",
		"SpeedMbps": 10000,
		"Status": {
			"Health": "OK",
			"State": "Enabled"
		},
		"VLAN": {
			"VLANId": 0
		}
	}`

// TestEthernetInterface tests the parsing of EthernetInterface objects.
func TestEthernetInterface(t *testing.T) {
	var result EthernetInterface
	err := json.NewDecoder(strings.NewReader(ethernetInterfaceBody)).Decode(&result)

	if err != nil {
		t.Errorf("Error decoding JSON: %s", err)
	}

	if result.ID != "NIC-0" {
		t.Errorf("Received invalid ID: %s", result.ID)
	}

	if result.Name != "Ethernet Interface" {
		t.Errorf("Received invalid name: %s", result.Name)
	}

	if !result.AutoNeg {
		t.Error("Auto negotiate should be True")
	}

	if !result.FullDuplex {
		t.Error("Full duplex should be True")
	}

	if len(result.IPv4Addresses) != 1 {
		t.Errorf("Expected number of IPv4Addresses, got: %d", len(result.IPv4Addresses))
	}

	if result.IPv4Addresses[0].AddressOrigin != IPv4LinkLocalIPv4AddressOrigin {
		t.Errorf("Should have received IPv4LinkLocal address origin, got: %s",
			result.IPv4Addresses[0].AddressOrigin)
	}

	if len(result.IPv6Addresses) != 0 {
		t.Errorf("Should be 0 IPv6 addresses, got: %d", len(result.IPv4Addresses))
	}

	if result.LinkStatus != LinkUpLinkStatus {
		t.Errorf("Should have received LinkUp status, got %s", result.LinkStatus)
	}

	if *result.SpeedMbps != 10000 {
		t.Errorf("Expected 10000 speed, got %d", result.SpeedMbps)
	}

	if result.VLAN.VLANID != 0 {
		t.Errorf("Expected VLAN ID 0, got %d", result.VLAN.VLANID)
	}
}

// TestEthernetInterfaceUpdate tests the Update call.
//
//nolint:funlen
func TestEthernetInterfaceUpdate(t *testing.T) {
	var result EthernetInterface
	err := json.NewDecoder(strings.NewReader(ethernetInterfaceBody)).Decode(&result)

	if err != nil {
		t.Errorf("Error decoding JSON: %s", err)
	}

	testClient := &TestClient{}
	result.SetClient(testClient)

	result.AutoNeg = false
	result.FQDN = "test.local"
	result.FullDuplex = true
	result.HostName = "test"
	result.InterfaceEnabled = false
	result.MACAddress = "de:ad:de:ad:de:ad"
	result.MTUSize = toRef(9216)
	result.SpeedMbps = toRef(1000)

	result.DHCPv4.DHCPEnabled = true
	result.DHCPv6.UseDNSServers = true
	label := uint(5)
	result.IPv6AddressPolicyTable = append(result.IPv6AddressPolicyTable, IPv6AddressPolicyEntry{Label: &label})
	result.StatelessAddressAutoConfig.IPv6AutoConfigEnabled = true
	result.VLAN.VLANID = 8

	err = result.Update()

	if err != nil {
		t.Errorf("Error making Update call: %s", err)
	}

	calls := testClient.CapturedCalls()

	if !strings.Contains(calls[0].Payload, "AutoNeg:false") {
		t.Errorf("Unexpected AutoNeg update payload: %s", calls[0].Payload)
	}

	if !strings.Contains(calls[0].Payload, "FQDN:test.local") {
		t.Errorf("Unexpected FQDN update payload: %s", calls[0].Payload)
	}

	if strings.Contains(calls[0].Payload, "FullDuplex") {
		t.Errorf("Unexpected FullDuplex in update payload: %s", calls[0].Payload)
	}

	if !strings.Contains(calls[0].Payload, "HostName:test") {
		t.Errorf("Unexpected HostName update payload: %s", calls[0].Payload)
	}

	if !strings.Contains(calls[0].Payload, "InterfaceEnabled:false") {
		t.Errorf("Unexpected InterfaceEnabled update payload: %s", calls[0].Payload)
	}

	if !strings.Contains(calls[0].Payload, "MACAddress:de:ad:de:ad:de:ad") {
		t.Errorf("Unexpected MACAddress update payload: %s", calls[0].Payload)
	}

	if !strings.Contains(calls[0].Payload, "MTUSize:9216") {
		t.Errorf("Unexpected MTUSize update payload: %s", calls[0].Payload)
	}

	if !strings.Contains(calls[0].Payload, "SpeedMbps:1000") {
		t.Errorf("Unexpected SpeedMbps update payload: %s", calls[0].Payload)
	}

	if strings.Contains(calls[0].Payload, "FullDuplex") {
		t.Errorf("Unexpected update for FullDuplex in payload: %s", calls[0].Payload)
	}

	if !strings.Contains(calls[0].Payload, "DHCPEnabled:true") {
		t.Errorf("Unexpected DHCPv4.DHCPEnabled update payload: %s", calls[0].Payload)
	}

	if !strings.Contains(calls[0].Payload, "UseDNSServers:true") {
		t.Errorf("Unexpected DHCPv6.UseDNSServers update payload: %s", calls[0].Payload)
	}

	if !strings.Contains(calls[0].Payload, "Label:5") {
		t.Errorf("Unexpected IPv6AddressPolicyTable Label update payload: %s", calls[0].Payload)
	}

	if !strings.Contains(calls[0].Payload, "IPv6AutoConfigEnabled:true") {
		t.Errorf("Unexpected StatelessAddressAutoConfig IPv6AutoConfigEnabled update payload: %s", calls[0].Payload)
	}

	if !strings.Contains(calls[0].Payload, "VLANId:8") {
		t.Errorf("Unexpected VLAN VLANID update payload: %s", calls[0].Payload)
	}
}

var ethernetInterfaceIPv6Body = `{
		"@odata.context": "/redfish/v1/$metadata#EthernetInterface.EthernetInterface",
		"@odata.id": "/redfish/v1/Systems/System-1/EthernetInterfaces/NIC-0",
		"@odata.type": "#EthernetInterface.v1_3_0.EthernetInterface",
		"IPv6Addresses": [
			{
				"Address": "FE80::B67A:F1FF:FECF:6462",
				"AddressOrigin": "SLAAC",
				"AddressState": "Preferred",
				"PrefixLength": 64
			},
			{
				"Address": "FDE1:53BA:E9A0:DE41::1649",
				"AddressOrigin": "DHCP",
				"AddressState": "Preferred",
				"PrefixLength": 128
			}
		],
		"Id": "NIC-0",
		"InterfaceEnabled": true,
		"LinkStatus": "LinkUp",
		"Links": {
			"Chassis": {
				"@odata.id": "/redfish/v1/Chassis/Chassis-1"
			}
		},
		"MACAddress": "f6:a9:26:e3:e6:32",
		"MTUSize": 1500,
		"Name": "Ethernet Interface",
		"NameServers": [
			"8.8.8.8"
		],
		"PermanentMACAddress": "f6:a9:26:e3:e6:32",
		"SpeedMbps": 10000,
		"Status": {
			"Health": "OK",
			"State": "Enabled"
		},
		"VLAN": {
			"VLANId": 0
		}
	}`

// TestEthernetInterface tests the parsing of EthernetInterface objects.
func TestEthernetInterfaceIPv6(t *testing.T) {
	var result EthernetInterface
	err := json.NewDecoder(strings.NewReader(ethernetInterfaceIPv6Body)).Decode(&result)

	if err != nil {
		t.Errorf("Error decoding JSON: %s", err)
	}

	if result.ID != "NIC-0" {
		t.Errorf("Received invalid ID: %s", result.ID)
	}

	if result.Name != "Ethernet Interface" {
		t.Errorf("Received invalid name: %s", result.Name)
	}

	if len(result.IPv6Addresses) != 2 {
		t.Errorf("Should be 2 IPv6 addresses, got: %d", len(result.IPv4Addresses))
	}

	if result.IPv6Addresses[0].PrefixLength != 64 {
		t.Errorf("The 1st IPv6 address's prefix length should be 64, got: %d", result.IPv6Addresses[0].PrefixLength)
	}

	if result.IPv6Addresses[1].PrefixLength != 128 {
		t.Errorf("The 3rd IPv6 address's prefix length should be 128, got: %d", result.IPv6Addresses[1].PrefixLength)
	}
}

// TestEthernetInterfaceUpdateStaticAddresses tests that unset members of
// static addresses are left out of the update payload.
func TestEthernetInterfaceUpdateStaticAddresses(t *testing.T) {
	tests := []struct {
		name   string
		change func(e *EthernetInterface)
		want   string
	}{
		{
			name: "IPv4 without gateway",
			change: func(e *EthernetInterface) {
				e.IPv4StaticAddresses = []IPv4Address{
					{Address: "10.0.0.5", SubnetMask: "255.255.255.0"},
				}
			},
			want: "map[IPv4StaticAddresses:[map[Address:10.0.0.5 SubnetMask:255.255.255.0]]]",
		},
		{
			name: "IPv4 with gateway",
			change: func(e *EthernetInterface) {
				e.IPv4StaticAddresses = []IPv4Address{
					{Address: "10.0.0.5", SubnetMask: "255.255.255.0", Gateway: "10.0.0.1"},
				}
			},
			want: "map[IPv4StaticAddresses:[map[Address:10.0.0.5 Gateway:10.0.0.1 SubnetMask:255.255.255.0]]]",
		},
		{
			name: "IPv4 with origin",
			change: func(e *EthernetInterface) {
				e.IPv4Addresses = []IPv4Address{
					{Address: "10.0.0.5", SubnetMask: "255.255.255.0", AddressOrigin: StaticIPv4AddressOrigin},
				}
			},
			want: "map[IPv4Addresses:[map[Address:10.0.0.5 AddressOrigin:Static SubnetMask:255.255.255.0]]]",
		},
		{
			name: "IPv6",
			change: func(e *EthernetInterface) {
				e.IPv6StaticAddresses = []IPv6StaticAddress{
					{Address: "2001:db8::5", PrefixLength: 64},
				}
			},
			want: "map[IPv6StaticAddresses:[map[Address:2001:db8::5 PrefixLength:64]]]",
		},
		{
			name: "IPv6 default gateway",
			change: func(e *EthernetInterface) {
				e.IPv6StaticDefaultGateways = []IPv6GatewayStaticAddress{
					{Address: "2001:db8::1", PrefixLength: 64},
				}
			},
			want: "map[IPv6StaticDefaultGateways:[map[Address:2001:db8::1 PrefixLength:64]]]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var result EthernetInterface
			if err := json.NewDecoder(strings.NewReader(ethernetInterfaceBody)).Decode(&result); err != nil {
				t.Fatalf("Error decoding JSON: %s", err)
			}

			testClient := &TestClient{}
			result.SetClient(testClient)

			tt.change(&result)

			if err := result.Update(); err != nil {
				t.Fatalf("Error making Update call: %s", err)
			}

			calls := testClient.CapturedCalls()
			if len(calls) != 1 {
				t.Fatalf("Expected one call, got %d", len(calls))
			}

			if calls[0].Payload != tt.want {
				t.Errorf("Unexpected update payload:\n got: %s\nwant: %s", calls[0].Payload, tt.want)
			}
		})
	}
}
