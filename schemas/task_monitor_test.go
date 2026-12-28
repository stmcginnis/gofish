//
// SPDX-License-Identifier: BSD-3-Clause
//

package schemas

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPostWithTask(t *testing.T) { //nolint:funlen
	tests := map[string]struct { //nolint:dupl // parallels TestPatchWithTask; the two mutating helpers are intentionally symmetric
		response         http.Response
		expectedTask     *TaskMonitorInfo
		expectedResponse bool
		expectedErr      string
	}{
		"post with sync response": {
			response: http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString("{}")),
			},
			expectedResponse: true,
		},
		"post with task monitor location": {
			response: http.Response{
				StatusCode: http.StatusAccepted,
				Header: http.Header{
					"Location": []string{"/TaskMonitor/1"},
				},
				Body: io.NopCloser(bytes.NewBufferString("garbage")),
			},
			expectedTask: &TaskMonitorInfo{
				TaskMonitor: "/TaskMonitor/1",
			},
		},
		"post with task monitor location and retry after date": {
			response: http.Response{
				StatusCode: http.StatusAccepted,
				Header: http.Header{
					"Location": []string{"/TaskMonitor/1"},
					// Retry-After is tested separately, use an absolute time to avoid delta diffs
					"Retry-After": []string{"Wed, 21 Oct 2015 07:28:00 GMT"},
				},
				Body: io.NopCloser(bytes.NewBufferString("garbage")),
			},
			expectedTask: &TaskMonitorInfo{
				TaskMonitor: "/TaskMonitor/1",
				RetryAfter:  time.Date(2015, 10, 21, 7, 28, 0, 0, time.UTC),
			},
		},
		"post with task monitor location, retry after and task body": {
			response: http.Response{
				StatusCode: http.StatusAccepted,
				Header: http.Header{
					"Location": []string{"/TaskMonitor/1"},
					// Retry-After is tested separately, use an absolute time to avoid delta diffs
					"Retry-After": []string{"Wed, 21 Oct 2015 07:28:00 GMT"},
				},
				Body: io.NopCloser(
					bytes.NewBufferString(
						`{"@odata.id": "/TaskService/Tasks/1", "@odata.type": "Task"}`,
					),
				),
			},
			expectedTask: &TaskMonitorInfo{
				TaskMonitor: "/TaskMonitor/1",
				RetryAfter:  time.Date(2015, 10, 21, 7, 28, 0, 0, time.UTC),
				Task: &Task{
					Entity: Entity{
						ODataID: "/TaskService/Tasks/1",
					},
					ODataType: "Task", // not actually the spec string
				},
			},
		},
		"post with error response": {
			response: http.Response{
				StatusCode: http.StatusInternalServerError,
				Body:       io.NopCloser(bytes.NewBufferString("{}")),
			},
			expectedErr: "500: {}",
		},
	}

	// Additional tests for 412 Precondition Failed fallback
	t.Run("post succeeds on first try without fallback", func(t *testing.T) {
		c := &TestClient{
			CustomReturnForActions: map[string][]any{
				http.MethodPost: {
					&http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(bytes.NewBufferString("{}")),
					},
				},
			},
		}
		res, _, err := PostWithTask(c, "/Action/test", map[string]string{}, map[string]string{"If-Match": `W/"gen-1"`}, false)
		RequireNoError(t, err)
		if res == nil {
			t.Fatal("expected response, got nil")
		}
		calls := c.CapturedCalls()
		if len(calls) != 1 {
			t.Fatalf("expected 1 call (no fallback), got %d", len(calls))
		}
	})

	t.Run("post retries without If-Match on 412", func(t *testing.T) {
		c := &TestClient{
			CustomReturnForActions: map[string][]any{
				http.MethodPost: {
					&http.Response{
						StatusCode: http.StatusPreconditionFailed,
						Body:       io.NopCloser(bytes.NewBufferString(`{"error":{"code":"Base.1.18.PreconditionFailed","message":"ETag mismatch"}}`)),
					},
					&http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(bytes.NewBufferString("{}")),
					},
				},
			},
		}
		headers := map[string]string{"If-Match": `W/"gen-1"`}
		res, _, err := PostWithTask(c, "/Action/test", map[string]string{}, headers, false)
		RequireNoError(t, err)
		if res == nil {
			t.Fatal("expected response, got nil")
		}
		calls := c.CapturedCalls()
		if len(calls) != 2 {
			t.Fatalf("expected 2 calls (412 + retry), got %d", len(calls))
		}
		// Verify If-Match was removed on retry
		if _, ok := headers["If-Match"]; ok {
			t.Error("expected If-Match to be removed from headers after 412 fallback")
		}
	})

	t.Run("post 412 fallback still fails with different error", func(t *testing.T) {
		c := &TestClient{
			CustomReturnForActions: map[string][]any{
				http.MethodPost: {
					&http.Response{
						StatusCode: http.StatusPreconditionFailed,
						Body:       io.NopCloser(bytes.NewBufferString(`{"error":{"code":"Base.1.18.PreconditionFailed","message":"ETag mismatch"}}`)),
					},
					&http.Response{
						StatusCode: http.StatusBadRequest,
						Body:       io.NopCloser(bytes.NewBufferString(`{"error":{"code":"Base.1.18.GeneralError","message":"Bad request"}}`)),
					},
				},
			},
		}
		_, _, err := PostWithTask(c, "/Action/test", map[string]string{}, map[string]string{"If-Match": `W/"gen-1"`}, false)
		RequireErrorContains(t, err, "400")
		calls := c.CapturedCalls()
		if len(calls) != 2 {
			t.Fatalf("expected 2 calls (412 + retry), got %d", len(calls))
		}
	})

	testURI := "/Action/test"
	testPayload := map[string]string{}
	var testHeaders map[string]string

	for name, test := range tests {
		test := test // to support older go
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			c := &TestClient{
				CustomReturnForActions: map[string][]any{
					http.MethodPost: {&test.response},
				},
			}

			res, taskMonitorInfo, err := PostWithTask(c, testURI, testPayload, testHeaders, false)
			if test.expectedErr != "" {
				RequireErrorContains(t, err, test.expectedErr)
			} else {
				RequireNoError(t, err)
			}

			if test.expectedTask != nil && test.expectedTask.Task != nil {
				test.expectedTask.Task.SetClient(c)
			}

			if test.expectedResponse {
				AssertEqual(t, &test.response, res)
			} else if test.expectedTask != nil {
				AssertEqualMsg(t, test.expectedTask.TaskMonitor, taskMonitorInfo.TaskMonitor,
					"expected task monitor %q, actual %q",
					test.expectedTask.TaskMonitor, taskMonitorInfo.TaskMonitor)
				if test.expectedTask.Task != nil {
					AssertEqualMsg(t, test.expectedTask.Task.ID, taskMonitorInfo.Task.ID,
						"expected task ID [%q], actual [%q]",
						test.expectedTask.Task.ID, taskMonitorInfo.Task.ID)
				}
			}
		})
	}
}

// multipartClient reads the multipart payload as the real client does, so the
// readers are consumed by each call, and records what each call sent.
type multipartClient struct {
	*TestClient
	sent []map[string]string
}

func (c *multipartClient) PostMultipartWithHeaders(url string, payload map[string]io.Reader, headers map[string]string) (*http.Response, error) {
	parts := make(map[string]string)
	for name, reader := range payload {
		b, err := io.ReadAll(reader)
		if err != nil {
			return nil, err
		}
		parts[name] = string(b)
	}
	c.sent = append(c.sent, parts)
	return c.TestClient.PostMultipartWithHeaders(url, nil, headers)
}

func newMultipartClient(statusCodes ...int) *multipartClient {
	c := &multipartClient{TestClient: &TestClient{CustomReturnForActions: map[string][]any{}}}
	for _, code := range statusCodes {
		c.CustomReturnForActions[http.MethodPost] = append(c.CustomReturnForActions[http.MethodPost],
			&http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader("{}"))})
	}
	return c
}

// TestPostMultipartRetryResendsPayload verifies that the retry after a 412
// sends the same payload as the first request, and not the empty files left
// after the first request has read them.
func TestPostMultipartRetryResendsPayload(t *testing.T) {
	file, err := os.Create(filepath.Join(t.TempDir(), "firmware.bin"))
	RequireNoError(t, err)
	defer file.Close()
	_, err = file.WriteString("HEADERFIRMWARE")
	RequireNoError(t, err)
	// A reader that the caller has already advanced must go back to where the
	// caller left it, not to its start.
	_, err = file.Seek(int64(len("HEADER")), io.SeekStart)
	RequireNoError(t, err)

	c := newMultipartClient(http.StatusPreconditionFailed, http.StatusOK)
	headers := map[string]string{"If-Match": `W/"gen-1"`}
	resp, _, err := PostWithTask(c, "/update", map[string]io.Reader{
		"UpdateParameters": strings.NewReader(`{"Targets":[]}`),
		"UpdateFile":       file,
	}, headers, true)
	defer DeferredCleanupHTTPResponse(resp)
	RequireNoError(t, err)

	want := map[string]string{"UpdateParameters": `{"Targets":[]}`, "UpdateFile": "FIRMWARE"}
	AssertEqual(t, []map[string]string{want, want}, c.sent)
	if _, ok := headers["If-Match"]; ok {
		t.Error("expected If-Match to be removed for the retry")
	}
}

// TestPostMultipartNoRetryWithoutSeeker verifies that the 412 is returned when
// the payload cannot be read a second time.
func TestPostMultipartNoRetryWithoutSeeker(t *testing.T) {
	c := newMultipartClient(http.StatusPreconditionFailed, http.StatusOK)
	resp, _, err := PostWithTask(c, "/update", map[string]io.Reader{
		"UpdateParameters": strings.NewReader("{}"),
		"UpdateFile":       bytes.NewBufferString("FIRMWARE"),
	}, map[string]string{"If-Match": `W/"gen-1"`}, true)
	DeferredCleanupHTTPResponse(resp)
	if !Is412PreconditionFailed(err) {
		t.Errorf("expected the 412 to be returned, got %v", err)
	}
	AssertEqual(t, []map[string]string{{"UpdateParameters": "{}", "UpdateFile": "FIRMWARE"}}, c.sent)
}

// brokenSeeker is a reader that fails on the given call to Seek.
type brokenSeeker struct {
	io.ReadSeeker
	failOn, calls int
}

func (s *brokenSeeker) Seek(offset int64, whence int) (int64, error) {
	s.calls++
	if s.calls == s.failOn {
		return 0, errors.New("seek failed")
	}
	return s.ReadSeeker.Seek(offset, whence)
}

// TestPostMultipartSeekError verifies that the 412 is returned, and not the
// error from Seek, if a reader does not report its position or cannot go back.
func TestPostMultipartSeekError(t *testing.T) {
	for name, failOn := range map[string]int{"position": 1, "rewind": 2} {
		t.Run(name, func(t *testing.T) {
			c := newMultipartClient(http.StatusPreconditionFailed, http.StatusOK)
			file := &brokenSeeker{ReadSeeker: strings.NewReader("FIRMWARE"), failOn: failOn}
			resp, _, err := PostWithTask(c, "/update", map[string]io.Reader{"UpdateFile": file},
				map[string]string{"If-Match": `W/"gen-1"`}, true)
			DeferredCleanupHTTPResponse(resp)
			if !Is412PreconditionFailed(err) {
				t.Errorf("expected the 412 to be returned, got %v", err)
			}
			AssertEqual(t, failOn, file.calls)
			AssertEqual(t, []map[string]string{{"UpdateFile": "FIRMWARE"}}, c.sent)
		})
	}
}

// TestObjectRequestsReturnError verifies that the functions that decode the
// response return the service's error, as there is no response to decode then.
func TestObjectRequestsReturnError(t *testing.T) {
	failing := func(method string, code int) *TestClient {
		return &TestClient{CustomReturnForActions: map[string][]any{
			method: {&http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader("{}"))}},
		}}
	}
	for name, tc := range map[string]struct {
		code int
		send func() (*ComputerSystem, *TaskMonitorInfo, error)
	}{
		"PostObject": {http.StatusBadRequest, func() (*ComputerSystem, *TaskMonitorInfo, error) {
			return PostObject[ComputerSystem](failing(http.MethodPost, http.StatusBadRequest), "/x", nil, nil)
		}},
		"PatchObject": {http.StatusBadRequest, func() (*ComputerSystem, *TaskMonitorInfo, error) {
			return PatchObject[ComputerSystem](failing(http.MethodPatch, http.StatusBadRequest), "/x", nil, nil)
		}},
		"PostObjectMultipart without retry": {http.StatusPreconditionFailed, func() (*ComputerSystem, *TaskMonitorInfo, error) {
			return PostObjectMultipart[ComputerSystem](newMultipartClient(http.StatusPreconditionFailed), "/x",
				map[string]io.Reader{"UpdateFile": bytes.NewBufferString("FIRMWARE")}, nil)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("panic: %v", r)
				}
			}()
			system, taskInfo, err := tc.send()
			var rfErr *Error
			if !errors.As(err, &rfErr) || rfErr.HTTPReturnedStatusCode != tc.code {
				t.Errorf("expected an error with status %d, got %v", tc.code, err)
			}
			if system != nil || taskInfo != nil {
				t.Errorf("expected no result, got %v and %v", system, taskInfo)
			}
		})
	}
}

func TestPatchWithTask(t *testing.T) { //nolint:funlen
	tests := map[string]struct { //nolint:dupl // parallels TestPostWithTask; the two mutating helpers are intentionally symmetric
		response         http.Response
		expectedTask     *TaskMonitorInfo
		expectedResponse bool
		expectedErr      string
	}{
		"patch with sync response": {
			response: http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString("{}")),
			},
			expectedResponse: true,
		},
		"patch with task monitor location": {
			response: http.Response{
				StatusCode: http.StatusAccepted,
				Header: http.Header{
					"Location": []string{"/TaskMonitor/1"},
				},
				Body: io.NopCloser(bytes.NewBufferString("garbage")),
			},
			expectedTask: &TaskMonitorInfo{
				TaskMonitor: "/TaskMonitor/1",
			},
		},
		"patch with task monitor location and retry after date": {
			response: http.Response{
				StatusCode: http.StatusAccepted,
				Header: http.Header{
					"Location": []string{"/TaskMonitor/1"},
					// Retry-After is tested separately, use an absolute time to avoid delta diffs
					"Retry-After": []string{"Wed, 21 Oct 2015 07:28:00 GMT"},
				},
				Body: io.NopCloser(bytes.NewBufferString("garbage")),
			},
			expectedTask: &TaskMonitorInfo{
				TaskMonitor: "/TaskMonitor/1",
				RetryAfter:  time.Date(2015, 10, 21, 7, 28, 0, 0, time.UTC),
			},
		},
		"patch with task monitor location, retry after and task body": {
			response: http.Response{
				StatusCode: http.StatusAccepted,
				Header: http.Header{
					"Location": []string{"/TaskMonitor/1"},
					// Retry-After is tested separately, use an absolute time to avoid delta diffs
					"Retry-After": []string{"Wed, 21 Oct 2015 07:28:00 GMT"},
				},
				Body: io.NopCloser(
					bytes.NewBufferString(
						`{"@odata.id": "/TaskService/Tasks/1", "@odata.type": "Task"}`,
					),
				),
			},
			expectedTask: &TaskMonitorInfo{
				TaskMonitor: "/TaskMonitor/1",
				RetryAfter:  time.Date(2015, 10, 21, 7, 28, 0, 0, time.UTC),
				Task: &Task{
					Entity: Entity{
						ODataID: "/TaskService/Tasks/1",
					},
					ODataType: "Task", // not actually the spec string
				},
			},
		},
		"patch with error response": {
			response: http.Response{
				StatusCode: http.StatusInternalServerError,
				Body:       io.NopCloser(bytes.NewBufferString("{}")),
			},
			expectedErr: "500: {}",
		},
	}

	// Additional tests for 412 Precondition Failed fallback
	t.Run("patch succeeds on first try without fallback", func(t *testing.T) {
		c := &TestClient{
			CustomReturnForActions: map[string][]any{
				http.MethodPatch: {
					&http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(bytes.NewBufferString("{}")),
					},
				},
			},
		}
		res, _, err := PatchWithTask(c, "/redfish/v1/Systems/1", map[string]string{}, map[string]string{"If-Match": `W/"gen-1"`})
		RequireNoError(t, err)
		if res == nil {
			t.Fatal("expected response, got nil")
		}
		calls := c.CapturedCalls()
		if len(calls) != 1 {
			t.Fatalf("expected 1 call (no fallback), got %d", len(calls))
		}
	})

	t.Run("patch retries without If-Match on 412", func(t *testing.T) {
		c := &TestClient{
			CustomReturnForActions: map[string][]any{
				http.MethodPatch: {
					&http.Response{
						StatusCode: http.StatusPreconditionFailed,
						Body:       io.NopCloser(bytes.NewBufferString(`{"error":{"code":"Base.1.18.PreconditionFailed","message":"ETag mismatch"}}`)),
					},
					&http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(bytes.NewBufferString("{}")),
					},
				},
			},
		}
		headers := map[string]string{"If-Match": `W/"gen-1"`}
		res, _, err := PatchWithTask(c, "/redfish/v1/Systems/1", map[string]string{}, headers)
		RequireNoError(t, err)
		if res == nil {
			t.Fatal("expected response, got nil")
		}
		calls := c.CapturedCalls()
		if len(calls) != 2 {
			t.Fatalf("expected 2 calls (412 + retry), got %d", len(calls))
		}
		// Verify If-Match was removed on retry
		if _, ok := headers["If-Match"]; ok {
			t.Error("expected If-Match to be removed from headers after 412 fallback")
		}
	})

	t.Run("patch 412 fallback still fails with different error", func(t *testing.T) {
		c := &TestClient{
			CustomReturnForActions: map[string][]any{
				http.MethodPatch: {
					&http.Response{
						StatusCode: http.StatusPreconditionFailed,
						Body:       io.NopCloser(bytes.NewBufferString(`{"error":{"code":"Base.1.18.PreconditionFailed","message":"ETag mismatch"}}`)),
					},
					&http.Response{
						StatusCode: http.StatusBadRequest,
						Body:       io.NopCloser(bytes.NewBufferString(`{"error":{"code":"Base.1.18.GeneralError","message":"Bad request"}}`)),
					},
				},
			},
		}
		_, _, err := PatchWithTask(c, "/redfish/v1/Systems/1", map[string]string{}, map[string]string{"If-Match": `W/"gen-1"`})
		RequireErrorContains(t, err, "400")
		calls := c.CapturedCalls()
		if len(calls) != 2 {
			t.Fatalf("expected 2 calls (412 + retry), got %d", len(calls))
		}
	})

	testURI := "/redfish/v1/Systems/1"
	testPayload := map[string]string{}
	var testHeaders map[string]string

	for name, test := range tests {
		test := test // to support older go
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			c := &TestClient{
				CustomReturnForActions: map[string][]any{
					http.MethodPatch: {&test.response},
				},
			}

			res, taskMonitorInfo, err := PatchWithTask(c, testURI, testPayload, testHeaders)
			if test.expectedErr != "" {
				RequireErrorContains(t, err, test.expectedErr)
			} else {
				RequireNoError(t, err)
			}

			if test.expectedTask != nil && test.expectedTask.Task != nil {
				test.expectedTask.Task.SetClient(c)
			}

			if test.expectedResponse {
				AssertEqual(t, &test.response, res)
			} else if test.expectedTask != nil {
				AssertEqualMsg(t, test.expectedTask.TaskMonitor, taskMonitorInfo.TaskMonitor,
					"expected task monitor %q, actual %q",
					test.expectedTask.TaskMonitor, taskMonitorInfo.TaskMonitor)
				if test.expectedTask.Task != nil {
					AssertEqualMsg(t, test.expectedTask.Task.ID, taskMonitorInfo.Task.ID,
						"expected task ID [%q], actual [%q]",
						test.expectedTask.Task.ID, taskMonitorInfo.Task.ID)
				}
			}
		})
	}
}

func TestPatchObject(t *testing.T) {
	raw := `{"PowerState": "On"}`
	c := &TestClient{
		CustomReturnForActions: map[string][]any{
			http.MethodPatch: {
				&http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(bytes.NewBufferString(raw)),
				},
			},
		},
	}

	expected := &ComputerSystem{
		PowerState: "On",
		RawData:    []byte(raw),
	}
	expected.SetClient(c)

	object, taskMonitor, err := PatchObject[ComputerSystem](c, "/redfish/v1/Systems/1", map[string]string{}, nil)
	RequireNoError(t, err)
	if taskMonitor != nil {
		t.Fatalf("expected no task monitor, got %v", taskMonitor)
	}
	AssertEqual(t, expected, object)
}

// TestTaskMonitorAbsoluteLocation verifies that a task monitor that the service
// sends as an absolute URL can be polled. The client adds its endpoint to the
// URI, so only the path may be kept.
func TestTaskMonitorAbsoluteLocation(t *testing.T) {
	c := &TestClient{CustomReturnForActions: map[string][]any{
		http.MethodPost: {
			&http.Response{
				StatusCode: http.StatusAccepted,
				Header:     http.Header{"Location": []string{"https://bmc.example/redfish/v1/TaskService/TaskMonitors/1?a=b"}},
				Body:       io.NopCloser(bytes.NewBufferString("")),
			},
		},
		http.MethodGet: {
			&http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewBufferString("{}"))},
		},
	}}

	resp, taskInfo, err := PostWithTask(c, "/Action/test", nil, nil, false)
	DeferredCleanupHTTPResponse(resp)
	RequireNoError(t, err)
	resp, err = WaitForTaskMonitor(context.Background(), c, 0, taskInfo, nil)
	DeferredCleanupHTTPResponse(resp)
	RequireNoError(t, err)

	calls := c.CapturedCalls()
	AssertEqual(t, "/redfish/v1/TaskService/TaskMonitors/1?a=b", calls[len(calls)-1].URL)
}

func TestWaitForTaskMonitor(t *testing.T) { //nolint: funlen
	startTime := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	testTaskMonitorURI := "/TaskService/TaskMonitors/1"

	complete0 := uint(0)
	complete100 := uint(100)
	tests := map[string]struct {
		PollRate        time.Duration
		CtxFunc         func(ctx context.Context) (context.Context, func())
		TaskMonitor     *TaskMonitorInfo
		ExpectedUpdates []*Task
		StatusChan      bool
		EndTime         time.Time
		ExpectErr       string
		Responses       []*http.Response
	}{
		"nil task monitor": {
			ExpectErr:   "task monitor is nil",
			TaskMonitor: nil,
			EndTime:     startTime,
		},
		"missing task uri": {
			ExpectErr:   "task monitor URI is missing",
			TaskMonitor: &TaskMonitorInfo{},
			EndTime:     startTime,
		},
		"done when first polled, error": {
			Responses: []*http.Response{
				{StatusCode: 500, Body: io.NopCloser(bytes.NewBufferString(""))},
			},
			ExpectErr:       "500:",
			ExpectedUpdates: []*Task{},
			StatusChan:      true,
			EndTime:         startTime, // no wait until first poll
			TaskMonitor: &TaskMonitorInfo{
				TaskMonitor: testTaskMonitorURI,
			},
		},
		"done when first polled, success": {
			Responses: []*http.Response{
				{StatusCode: 200, Body: io.NopCloser(bytes.NewBufferString(""))},
			},
			ExpectedUpdates: []*Task{},
			StatusChan:      true,
			EndTime:         startTime,
			TaskMonitor: &TaskMonitorInfo{
				TaskMonitor: testTaskMonitorURI,
			},
		},
		"two polls, then success": {
			Responses: []*http.Response{
				{StatusCode: 202, Body: io.NopCloser(bytes.NewBufferString(""))},
				{StatusCode: 202, Body: io.NopCloser(bytes.NewBufferString(""))},
				{StatusCode: 200, Body: io.NopCloser(bytes.NewBufferString(""))},
			},
			ExpectedUpdates: []*Task{nil, nil},
			StatusChan:      true,
			EndTime:         startTime.Add(20 * time.Second),
			TaskMonitor: &TaskMonitorInfo{
				TaskMonitor: testTaskMonitorURI,
			},
		},
		"two polls, then success, nil status channel": {
			Responses: []*http.Response{
				{StatusCode: 202, Body: io.NopCloser(bytes.NewBufferString(""))},
				{StatusCode: 202, Body: io.NopCloser(bytes.NewBufferString(""))},
				{StatusCode: 200, Body: io.NopCloser(bytes.NewBufferString(""))},
			},
			EndTime: startTime.Add(20 * time.Second),
			TaskMonitor: &TaskMonitorInfo{
				TaskMonitor: testTaskMonitorURI,
			},
		},
		"two polls, then fail": {
			Responses: []*http.Response{
				{StatusCode: 202, Body: io.NopCloser(bytes.NewBufferString(""))},
				{StatusCode: 202, Body: io.NopCloser(bytes.NewBufferString(""))},
				{StatusCode: 500, Body: io.NopCloser(bytes.NewBufferString(""))},
			},
			ExpectedUpdates: []*Task{nil, nil},
			StatusChan:      true,
			EndTime:         startTime.Add(20 * time.Second),
			TaskMonitor: &TaskMonitorInfo{
				TaskMonitor: testTaskMonitorURI,
			},
			ExpectErr: "500:",
		},
		"two polls, then success, initial wait time": {
			Responses: []*http.Response{
				{StatusCode: 202, Body: io.NopCloser(bytes.NewBufferString(""))},
				{StatusCode: 202, Body: io.NopCloser(bytes.NewBufferString(""))},
				{StatusCode: 200, Body: io.NopCloser(bytes.NewBufferString(""))},
			},
			ExpectedUpdates: []*Task{nil, nil},
			StatusChan:      true,
			EndTime:         startTime.Add(40 * time.Second),
			TaskMonitor: &TaskMonitorInfo{
				RetryAfter:  startTime.Add(20 * time.Second),
				TaskMonitor: testTaskMonitorURI,
			},
		},
		"two polls, with retry-after in response": {
			Responses: []*http.Response{
				{StatusCode: 202, Body: io.NopCloser(bytes.NewBufferString(""))},
				{StatusCode: 202,
					Header: http.Header{"Retry-After": []string{"1"}},
					Body:   io.NopCloser(bytes.NewBufferString(""))},
				{StatusCode: 200, Body: io.NopCloser(bytes.NewBufferString(""))},
			},
			ExpectedUpdates: []*Task{nil, nil},
			StatusChan:      true,
			EndTime:         startTime.Add((1 + 20 + 10) * time.Second),
			TaskMonitor: &TaskMonitorInfo{
				RetryAfter:  startTime.Add(20 * time.Second),
				TaskMonitor: testTaskMonitorURI,
			},
		},
		"context timeout during initial wait": {
			CtxFunc: func(ctx context.Context) (context.Context, func()) {
				return context.WithTimeout(ctx, 1*time.Nanosecond)
			},
			Responses: []*http.Response{
				{StatusCode: 202, Body: io.NopCloser(bytes.NewBufferString(""))},
				{StatusCode: 202,
					Header: http.Header{"Retry-After": []string{"1"}},
					Body:   io.NopCloser(bytes.NewBufferString(""))},
				{StatusCode: 200, Body: io.NopCloser(bytes.NewBufferString(""))},
			},
			ExpectedUpdates: []*Task{},
			StatusChan:      true,
			EndTime:         startTime.Add(10 * time.Second),
			TaskMonitor: &TaskMonitorInfo{
				RetryAfter:  startTime.Add(20 * time.Second),
				TaskMonitor: testTaskMonitorURI,
			},
			ExpectErr: context.DeadlineExceeded.Error(),
		},
		"context timeout during task poll": {
			CtxFunc: func(ctx context.Context) (context.Context, func()) {
				return context.WithTimeout(ctx, 10*time.Millisecond)
			},
			Responses: []*http.Response{
				{StatusCode: 202, Body: io.NopCloser(bytes.NewBufferString(""))},
				{StatusCode: 202,
					Header: http.Header{"Retry-After": []string{"1"}},
					Body:   io.NopCloser(bytes.NewBufferString(""))},
				{StatusCode: 200, Body: io.NopCloser(bytes.NewBufferString(""))},
			},
			ExpectedUpdates: []*Task{nil},
			StatusChan:      true,
			EndTime:         startTime.Add(10 * time.Second),
			TaskMonitor: &TaskMonitorInfo{
				RetryAfter:  startTime.Add(2 * time.Second),
				TaskMonitor: testTaskMonitorURI,
			},
			ExpectErr: context.DeadlineExceeded.Error(),
		},
		"two polls, then success with task status": {
			Responses: []*http.Response{
				{StatusCode: 202, Body: io.NopCloser(bytes.NewBufferString(
					`{"TaskState": "Running", "PercentComplete": 0}`,
				))},
				{StatusCode: 202, Body: io.NopCloser(bytes.NewBufferString(
					`{"TaskState": "Running", "PercentComplete": 100}`,
				))},
				{StatusCode: 200, Body: io.NopCloser(bytes.NewBufferString(""))},
			},
			ExpectedUpdates: []*Task{
				{TaskState: "Running", PercentComplete: &complete0},
				{TaskState: "Running", PercentComplete: &complete100},
			},
			StatusChan: true,
			EndTime:    startTime.Add(20 * time.Second),
			TaskMonitor: &TaskMonitorInfo{
				TaskMonitor: testTaskMonitorURI,
			},
		},
	}

	for name, test := range tests {
		test := test // to support older go versions
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// set a default poll rate so tests run quickly
			if test.PollRate == 0 {
				test.PollRate = 20 * time.Millisecond
			}

			// rescale retry-after to milliseconds until we have synctest
			if test.TaskMonitor != nil && !test.TaskMonitor.RetryAfter.IsZero() {
				test.TaskMonitor.RetryAfter = time.Now().Add(test.TaskMonitor.RetryAfter.Sub(startTime) * (time.Millisecond / time.Second))
			}

			// synctest.Test(t, func(t *testing.T) {
			c := &TestClient{
				CustomReturnForActions: map[string][]any{},
			}

			for _, resp := range test.Responses {
				c.CustomReturnForActions[http.MethodGet] = append(c.CustomReturnForActions[http.MethodGet], resp)
			}

			var statusChan chan *Task
			var statusChanWg sync.WaitGroup
			if test.StatusChan {
				statusChan = make(chan *Task)
				statusChanWg.Add(1)
				go func() {
					defer statusChanWg.Done()
					i := 0
					for status := range statusChan {
						RequireLessMsg(t, i, len(test.ExpectedUpdates), "test got %d response but only expects %d", i+1, len(test.ExpectedUpdates))
						expectedStatus := test.ExpectedUpdates[i]
						if expectedStatus != nil {
							expectedStatus.SetClient(c)
						}

						if expectedStatus != nil && status != nil {
							AssertEqualMsg(t, expectedStatus.TaskState, status.TaskState,
								"status update [%d], expected task state %q, actual %q",
								i, expectedStatus.TaskState, status.TaskState)
							if expectedStatus.PercentComplete == nil {
								AssertEqualMsg(t, nil, status.PercentComplete,
									"status update [%d], expected nil percent complete, actual [%d]",
									i, *status.PercentComplete)
							} else {
								AssertEqualMsg(t, *expectedStatus.PercentComplete, *status.PercentComplete,
									"status update [%d], expected percent complete [%d], actual [%d]",
									i, expectedStatus.PercentComplete, status.PercentComplete)
							}
						}
						// AssertEqualMsg(t, expectedStatus, status
						i++
					}
					AssertEqual(t, len(test.ExpectedUpdates), i)
				}()
			}

			ctx := context.Background()
			if test.CtxFunc != nil {
				var cancel func()
				ctx, cancel = test.CtxFunc(ctx)
				if cancel != nil {
					t.Cleanup(cancel)
				}
			}

			var resp *http.Response
			var err error
			done := make(chan bool)
			go func() {
				resp, err = WaitForTaskMonitor(ctx, c, test.PollRate, test.TaskMonitor, statusChan)
				if statusChan != nil {
					close(statusChan)
				}
				done <- true
			}()

			// for {
			// 	synctest.Wait()
			// 	select {
			// 	case <-done:
			// 	default:
			// 		time.Sleep(1 * time.Second) // advance time in the bubble
			// 		continue
			// 	}

			<-done
			statusChanWg.Wait()

			// EndTime comparisons will be a bit flaky without synctest, disabling
			// currTime := time.Now().UTC()
			// AssertEqual(t, test.EndTime.UTC(), currTime)

			if test.ExpectErr != "" {
				RequireErrorContains(t, err, test.ExpectErr)
			} else {
				RequireNoError(t, err)
				AssertEqual(t, test.Responses[len(test.Responses)-1], resp)
			}
			// 		return
			// 	}
			// })
		})
	}
}

func TestWaitForTaskMonitorObject(t *testing.T) {
	raw := `{"PowerState": "On"}`
	c := &TestClient{
		CustomReturnForActions: map[string][]any{
			http.MethodGet: {
				&http.Response{
					StatusCode: 200,
					Body:       io.NopCloser(bytes.NewBufferString(raw)),
				},
			},
		},
	}

	expected := &ComputerSystem{
		PowerState: "On",
		RawData:    []byte(raw),
	}
	expected.SetClient(c)

	ctx := context.Background() // go1.24 adds t.Context()

	object, _, err := WaitForTaskMonitorObject[ComputerSystem](
		ctx, c, 0, &TaskMonitorInfo{TaskMonitor: "/Monitor"}, nil,
	)
	RequireNoError(t, err)
	AssertEqual(t, expected, object)
}

// TestWaitForTaskMonitorRetryAfterElapsed verifies that a Retry-After that is
// zero or already in the past, for example because the service's clock is
// behind, does not make WaitForTaskMonitor poll without waiting.
func TestWaitForTaskMonitorRetryAfterElapsed(t *testing.T) {
	const pollRate = 20 * time.Millisecond
	for name, retryAfter := range map[string]string{
		"zero":      "0",
		"past date": "Sat, 01 Jan 2000 00:00:00 GMT",
	} {
		retryAfter := retryAfter // to support older go versions
		t.Run(name, func(t *testing.T) {
			accepted := func() *http.Response {
				return &http.Response{
					StatusCode: http.StatusAccepted,
					Header:     http.Header{"Retry-After": []string{retryAfter}},
					Body:       io.NopCloser(bytes.NewBufferString("")),
				}
			}
			c := &TestClient{CustomReturnForActions: map[string][]any{
				http.MethodGet: {
					accepted(), accepted(), accepted(),
					&http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewBufferString(""))},
				},
			}}

			start := time.Now()
			resp, err := WaitForTaskMonitor(context.Background(), c, pollRate, &TaskMonitorInfo{TaskMonitor: "/Monitor"}, nil)
			elapsed := time.Since(start)
			DeferredCleanupHTTPResponse(resp)
			RequireNoError(t, err)
			if elapsed < 3*pollRate {
				t.Errorf("expected at least %s for 3 waits, took %s", 3*pollRate, elapsed)
			}
		})
	}
}

// cancelingClient cancels a context while it answers a GET, so the context is
// done by the time WaitForTaskMonitor gets the response.
type cancelingClient struct {
	*TestClient
	cancel context.CancelFunc
}

func (c *cancelingClient) Get(url string) (*http.Response, error) {
	c.cancel()
	return c.TestClient.Get(url)
}

// stalledBody blocks when it is read past its content, until it is closed, like
// the body of a service that stops sending in the middle of a response.
type stalledBody struct {
	content io.Reader
	onRead  func()
	closed  chan struct{}
	once    sync.Once
}

func newStalledBody(content string, onRead func()) *stalledBody {
	return &stalledBody{content: bytes.NewBufferString(content), onRead: onRead, closed: make(chan struct{})}
}

func (b *stalledBody) Read(p []byte) (int, error) {
	b.onRead()
	if n, err := b.content.Read(p); err == nil {
		return n, nil
	}
	<-b.closed
	return 0, http.ErrBodyReadAfterClose
}

func (b *stalledBody) Close() error {
	b.once.Do(func() { close(b.closed) })
	return nil
}

// TestWaitForTaskMonitorContextDone verifies that WaitForTaskMonitor returns when
// its context is done, with a client that has no GetWithContext. It must not wait
// for a receiver, or for the rest of a response that the service does not finish.
func TestWaitForTaskMonitorContextDone(t *testing.T) {
	const running = `{"TaskState": "Running"}`
	nothing := func() {}
	for name, tc := range map[string]struct {
		// client returns a client that calls cancel at the time to test.
		client   func(response *http.Response, cancel func()) Client
		body     func(cancel func()) *stalledBody
		taskChan chan *Task
	}{
		"during the request": {
			client: func(response *http.Response, cancel func()) Client {
				return &cancelingClient{testClientReturning(response), cancel}
			},
			body: func(func()) *stalledBody { return newStalledBody(running, nothing) },
		},
		"during the request, unread channel": {
			client: func(response *http.Response, cancel func()) Client {
				return &cancelingClient{testClientReturning(response), cancel}
			},
			body:     func(func()) *stalledBody { return newStalledBody(running, nothing) },
			taskChan: make(chan *Task),
		},
		"reading the task, unread channel": {
			client:   func(response *http.Response, _ func()) Client { return testClientReturning(response) },
			body:     func(cancel func()) *stalledBody { return newStalledBody(running, cancel) },
			taskChan: make(chan *Task),
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			body := tc.body(cancel)
			defer body.Close()
			c := tc.client(&http.Response{StatusCode: http.StatusAccepted, Body: body}, cancel)

			done := make(chan error, 1)
			go func() {
				_, err := WaitForTaskMonitor(ctx, c, time.Second, &TaskMonitorInfo{TaskMonitor: "/Monitor"}, tc.taskChan)
				done <- err
			}()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Errorf("expected the context error, got %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("still blocked after the context was done")
			}
		})
	}
}

func testClientReturning(response *http.Response) *TestClient {
	return &TestClient{CustomReturnForActions: map[string][]any{http.MethodGet: {response}}}
}

func TestPollDelay(t *testing.T) {
	const pastDate = "Sat, 01 Jan 2000 00:00:00 GMT"
	for name, tc := range map[string]struct {
		retryAfter      string
		defaultPollRate time.Duration
		want            time.Duration
		// elapses is set if the wait is counted from when the header was
		// parsed, so it is a little shorter than want when it is returned.
		elapses bool
	}{
		"no header":                   {"", 10 * time.Second, 10 * time.Second, false},
		"invalid":                     {"soon", 10 * time.Second, 10 * time.Second, false},
		"longer than the default":     {"30", 10 * time.Second, 30 * time.Second, true},
		"shorter than the default":    {"5", 10 * time.Second, 5 * time.Second, true},
		"zero":                        {"0", 10 * time.Second, minRetryAfter, false},
		"past date":                   {pastDate, 10 * time.Second, minRetryAfter, false},
		"zero, fast default":          {"0", 50 * time.Millisecond, 50 * time.Millisecond, false},
		"past date, fast default":     {pastDate, 50 * time.Millisecond, 50 * time.Millisecond, false},
		"seconds overflow a Duration": {"9223372036854775807", 10 * time.Second, minRetryAfter, false},
	} {
		t.Run(name, func(t *testing.T) {
			got := pollDelay(tc.retryAfter, tc.defaultPollRate)
			if tc.elapses {
				if got > tc.want || got < tc.want-time.Second {
					t.Errorf("expected just under %s, got %s", tc.want, got)
				}
			} else if got != tc.want {
				t.Errorf("expected %s, got %s", tc.want, got)
			}
		})
	}
}
