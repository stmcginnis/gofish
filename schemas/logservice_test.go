//
// SPDX-License-Identifier: BSD-3-Clause
//

package schemas

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

var logServiceBodyTmpl = `{
		"@odata.context": "/redfish/v1/$metadata#LogService.LogService",
		"@odata.type": "#LogService.v1_0_0.LogService",
		"@odata.id": "/redfish/v1/LogService",
		"Id": "LogService-1",
		"Name": "LogServiceOne",
		"Description": "LogService One",
		"DateTime": "2012-03-07T14:44+06:00",
		"Entries": {
			"@odata.id": "/redfish/v1/LogEntryCollection"
		},
		"LogEntryType": "Event",
		"MaxNumberOfRecords": 1000,
		"OverWritePolicy": "WrapsWhenFull",
		"ServiceEnabled": true,
		"Status": {
			"State": "Enabled",
			"Health": "OK"
		},
		"Actions": {
			"#LogService.ClearLog": {
				"target": "/redfish/v1/Managers/BMC/LogServices/Log/Actions/LogService.ClearLog"
			}%s
		}
	}`

var logServiceBody = fmt.Sprintf(logServiceBodyTmpl, `
	, "#LogService.CollectDiagnosticData": {
		"target": "/redfish/v1/Managers/BMC/LogServices/Log/Actions/LogService.CollectDiagnosticData",
		"@Redfish.ActionInfo": "/redfish/v1/Managers/BMC/LogServices/Log/CollectDiagnosticDataActionInfo"
	}
`)
var logServiceBodyNoDiag = fmt.Sprintf(logServiceBodyTmpl, "")

// TestLogService tests the parsing of LogService objects.
func TestLogService(t *testing.T) {
	var result LogService
	err := json.NewDecoder(strings.NewReader(logServiceBody)).Decode(&result)

	if err != nil {
		t.Errorf("Error decoding JSON: %s", err)
	}

	if result.ID != "LogService-1" {
		t.Errorf("Received invalid ID: %s", result.ID)
	}

	if result.Name != "LogServiceOne" {
		t.Errorf("Received invalid name: %s", result.Name)
	}

	if result.entries != "/redfish/v1/LogEntryCollection" {
		t.Errorf("Received invalid log entry collection: %s", result.entries)
	}

	if result.LogEntryType != EventLogEntryTypes {
		t.Errorf("Received %s log entry type", result.LogEntryType)
	}

	if result.MaxNumberOfRecords != 1000 {
		t.Errorf("Received %d max number of records", result.MaxNumberOfRecords)
	}

	if result.OverWritePolicy != WrapsWhenFullLogServiceOverWritePolicy {
		t.Errorf("Received %s overwrite policy", result.OverWritePolicy)
	}

	if !result.ServiceEnabled {
		t.Error("Service should be enabled")
	}

	if result.clearLogTarget != "/redfish/v1/Managers/BMC/LogServices/Log/Actions/LogService.ClearLog" {
		t.Errorf("Invalid ClearLog target: %s", result.clearLogTarget)
	}

	if result.collectDiagnosticDataTarget != "/redfish/v1/Managers/BMC/LogServices/Log/Actions/LogService.CollectDiagnosticData" {
		t.Errorf("Invalid CollectDiagnosticData target: %s", result.collectDiagnosticDataTarget)
	}

	if result.collectDiagnosticInfoTarget != "/redfish/v1/Managers/BMC/LogServices/Log/CollectDiagnosticDataActionInfo" {
		t.Errorf("Invalid CollectDiagnosticData ActionInfo target: %s", result.collectDiagnosticInfoTarget)
	}
}

func initLogServiceClient(t *testing.T, template string) (*LogService, *TestClient) {
	var result LogService
	err := json.NewDecoder(strings.NewReader(template)).Decode(&result)

	if err != nil {
		t.Errorf("Error decoding JSON: %s", err)
	}

	testClient := &TestClient{}
	result.SetClient(testClient)
	return &result, testClient
}

// TestLogServiceUpdate tests the Update call.
func TestLogServiceUpdate(t *testing.T) {
	result, testClient := initLogServiceClient(t, logServiceBody)

	result.ServiceEnabled = false
	err := result.Update()

	if err != nil {
		t.Errorf("Error making Update call: %s", err)
	}

	calls := testClient.CapturedCalls()

	if !strings.Contains(calls[0].Payload, "ServiceEnabled:false") {
		t.Errorf("Unexpected ServiceEnabled update payload: %s", calls[0].Payload)
	}
}

// TestLogServiceCollectDiagnosticsDataSuccess
func TestLogServiceCollectDiagnosticsDataSuccess(t *testing.T) {
	logSvc, testClient := initLogServiceClient(t, logServiceBody)

	if !logSvc.SupportsCollectDiagnosticData() {
		t.Errorf("Log service doesn't support diagnostic data")
	}

	diagnosticLocation := "/redfish/v1/Managers/BMC/LogServices/Log/Entries/10"

	testClient.CustomReturnForActions = map[string][]any{
		http.MethodPost: []any{
			&http.Response{
				StatusCode: http.StatusCreated,
				Header: http.Header{
					"Location": []string{diagnosticLocation},
				},
				Body: io.NopCloser(strings.NewReader(`
				{
					"error": {
						"code": "Base.1.12.Success",
						"message": "Successfully Completed Request",
						"@Message.ExtendedInfo": [
							{
								"MessageId": "Base.1.12.Success",
								"Message": "Successfully Completed Request",
								"MessageSeverity": "OK",
								"Resolution": "None",
								"@odata.type": "#Message.v1_1_2.Message"
							}
						]
					}
				}
			`)),
			},
		}}

	location, _, err := logSvc.CollectDiagnosticData(&LogServiceCollectDiagnosticDataParameters{
		DiagnosticDataType: ManagerLogDiagnosticDataTypes,
	})
	if err != nil {
		t.Errorf("Error triggering diagnostic data: %s", err)
	}

	assertEquals(t, diagnosticLocation, location)
}

// TestLogServiceCollectDiagnosticsDataNoLocation checks that a synchronous
// response without a Location header returns an empty location and no error.
func TestLogServiceCollectDiagnosticsDataNoLocation(t *testing.T) {
	logSvc, testClient := initLogServiceClient(t, logServiceBody)

	testClient.CustomReturnForActions = map[string][]any{
		http.MethodPost: []any{
			&http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{},
				Body:       io.NopCloser(strings.NewReader(`{}`)),
			},
		}}

	location, taskInfo, err := logSvc.CollectDiagnosticData(&LogServiceCollectDiagnosticDataParameters{
		DiagnosticDataType: ManagerLogDiagnosticDataTypes,
	})
	if err != nil {
		t.Errorf("Error triggering diagnostic data: %s", err)
	}
	if taskInfo != nil {
		t.Errorf("Unexpected task info: %+v", taskInfo)
	}

	assertEquals(t, "", location)
}

// TestLogServiceCollectDiagnosticsDataAbsoluteLocation checks that the path is
// returned when the service sends the Location header as an absolute URL.
func TestLogServiceCollectDiagnosticsDataAbsoluteLocation(t *testing.T) {
	logSvc, testClient := initLogServiceClient(t, logServiceBody)
	entryURI := "/redfish/v1/Managers/BMC/LogServices/Log/Entries/10"

	testClient.CustomReturnForActions = map[string][]any{
		http.MethodPost: []any{
			&http.Response{
				StatusCode: http.StatusCreated,
				Header:     http.Header{"Location": []string{"https://bmc.example" + entryURI}},
				Body:       io.NopCloser(strings.NewReader(`{}`)),
			},
		}}

	location, _, err := logSvc.CollectDiagnosticData(&LogServiceCollectDiagnosticDataParameters{
		DiagnosticDataType: ManagerLogDiagnosticDataTypes,
	})
	if err != nil {
		t.Errorf("Error triggering diagnostic data: %s", err)
	}

	assertEquals(t, entryURI, location)
}

// TestLogServiceCollectDiagnosticsDataUnsupported
func TestLogServiceCollectionDiagnosticsDataUnsupported(t *testing.T) {
	logSvc, _ := initLogServiceClient(t, logServiceBodyNoDiag)

	if logSvc.SupportsCollectDiagnosticData() {
		t.Errorf("log service unexpectedly supports diagnostic data")
	}
}

func TestLogServiceCollectDiagnosticsActionInfo(t *testing.T) {
	logSvc, testClient := initLogServiceClient(t, logServiceBody)

	testClient.CustomReturnForActions = map[string][]any{
		http.MethodGet: {
			&http.Response{
				StatusCode: http.StatusOK,
				// just the example ActionInfo from DSP0268 6.3.4
				Body: io.NopCloser(strings.NewReader(actionInfoBody)),
			},
		}}

	actionInfo, err := logSvc.CollectDiagnosticDataActionInfo()
	if err != nil {
		t.Errorf("Error getting diagnostic action info: %s", err)
	}

	if actionInfo.ODataType != "#ActionInfo.v1_4_2.ActionInfo" {
		t.Errorf("Invalid action info type: %s", actionInfo.ODataType)
	}

	// not thoroughly testing the ActionInfo parsing - that will be handled in its own unit test
}
