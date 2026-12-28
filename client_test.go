//
// SPDX-License-Identifier: BSD-3-Clause
//

package gofish

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stmcginnis/gofish/schemas"
)

const (
	errMsg = `{
      "code": "Base.1.0.GeneralError",
      "message": "A general error has occurred. See ExtendedInfo for more information.",
      "@Message.ExtendedInfo": [
          {
              "MessageId": "Base.1.0.PropertyValueNotInList",
              "Message": "The value Red for the property IndicatorLED is not in the list of acceptable values",
              "MessageArgs": [
                  "RED",
                  "IndicatorLED"
              ],
              "Severity": "Warning",
              "Resolution": "Remove the property from the request body and resubmit the request if the operation failed"
          },
          {
              "MessageId": "Base.1.0.PropertyNotWriteable",
              "Message": "The property SKU is a read only property and cannot be assigned a value",
              "MessageArgs": [
                  "SKU"
              ],
              "Severity": "Warning",
              "Resolution": "Remove the property from the request body and resubmit the request if the operation failed"
          }
      ]
  }`
	expectErrorStatus         = `{"error": ` + errMsg + "}"
	nonErrorStructErrorStatus = "Internal Server Error"
)

func testError(code int, t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
		w.Write([]byte(expectErrorStatus)) //nolint
	}))
	defer ts.Close()

	_, err := Connect(ClientConfig{Endpoint: ts.URL, HTTPClient: ts.Client()})
	if err == nil {
		t.Error("Update call should fail")
	}
	errStruct, ok := err.(*schemas.Error)
	if !ok {
		t.Errorf("%d should return known error type: %v", code, err)
	}

	schemas.AssertEqual(t, code, errStruct.HTTPReturnedStatusCode)
	schemas.AssertEqual(t, "A general error has occurred. See ExtendedInfo for more information.", errStruct.Message)
	schemas.AssertEqual(t, 2, len(errStruct.ExtendedInfos))
	schemas.AssertEqual(t, "Base.1.0.GeneralError", errStruct.Code)
}

// TestError400 tests the parsing of error reply.
func TestError400(t *testing.T) {
	testError(400, t)
}

// TestError404 tests the parsing of error reply.
func TestError404(t *testing.T) {
	testError(404, t)
}

// TestErrorOther tests failures that do not return an Error struct
func TestErrorOther(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(500)
		w.Write([]byte(nonErrorStructErrorStatus)) //nolint
	}))
	defer ts.Close()

	_, err := Connect(ClientConfig{Endpoint: ts.URL, HTTPClient: ts.Client()})
	if err == nil {
		t.Error("connect should fail")
	}
	errStruct, ok := err.(*schemas.Error)
	if !ok {
		t.Errorf("call should return known error type: %v", err)
	}
	if errStruct.HTTPReturnedStatusCode != 500 {
		t.Errorf("The error code is different from 500")
	}
	if err.Error() != "500: Internal Server Error" {
		t.Errorf("Expected '500: %s', got '%s'", nonErrorStructErrorStatus, err.Error())
	}
}

// TestConnectContextTimeout
func TestConnectContextTimeout(t *testing.T) {
	// ctx will timeout very quickly
	ctx, cancel := context.WithTimeout(
		context.Background(),
		1*time.Microsecond)
	defer cancel()

	_, err := ConnectContext(
		ctx,
		ClientConfig{
			Endpoint: "https://testContextTimeout.com",
		})

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Error("Context should timeout")
	}
}

func TestServiceGetter(t *testing.T) {
	type serviceGetter interface {
		GetService() *Service
	}

	var sg serviceGetter = &APIClient{}
	if sg.GetService() != nil {
		t.Errorf("Empty client should return a nil service")
	}
}

// TestConnectContextCancel
func TestConnectContextCancel(t *testing.T) {
	// ctx will be cancelled
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := ConnectContext(
		ctx,
		ClientConfig{
			Endpoint: "https://testContextCancel.com",
		})

	if !errors.Is(err, context.Canceled) {
		t.Error("Context should be cancelled")
	}
}

// TestConnectDefaultContextTimeout
func TestConnectDefaultContextTimeout(t *testing.T) {
	// ctx will timeout very quickly
	ctx, cancel := context.WithTimeout(
		context.Background(),
		1*time.Microsecond)
	defer cancel()

	_, err := ConnectDefaultContext(
		ctx,
		"https://testContextTimeout.com",
	)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Error("Context should timeout")
	}
}

// TestConnectDefaultContextCancel
func TestConnectDefaultContextCancel(t *testing.T) {
	// ctx will be cancelled
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := ConnectDefaultContext(
		ctx,
		"https://testContextCancel.com",
	)

	if !errors.Is(err, context.Canceled) {
		t.Error("Context should be cancelled")
	}
}

// TestGetWithHeadersNotModified verifies that a 304 Not Modified response to a
// conditional GET is reported as schemas.ErrNotModified with the response left
// intact so the caller can read the Etag for cache bookkeeping.
func TestGetWithHeadersNotModified(t *testing.T) {
	const etag = `"abc123"`
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") != etag {
			t.Errorf("expected If-None-Match %q, got %q", etag, r.Header.Get("If-None-Match"))
		}
		w.Header().Set("Etag", etag)
		w.WriteHeader(http.StatusNotModified)
	}))
	defer ts.Close()

	client := &APIClient{
		ctx:        context.Background(),
		endpoint:   ts.URL,
		HTTPClient: ts.Client(),
		sem:        make(chan bool, 1),
	}

	resp, err := client.GetWithHeaders("/redfish/v1/Chassis/1/Thermal",
		map[string]string{"If-None-Match": etag})
	if resp != nil {
		defer schemas.DeferredCleanupHTTPResponse(resp)
	}

	if !errors.Is(err, schemas.ErrNotModified) {
		t.Fatalf("expected schemas.ErrNotModified, got %v", err)
	}
	if resp == nil {
		t.Fatal("expected the response to be returned intact on 304, got nil")
	}
	if got := resp.Header.Get("Etag"); got != etag {
		t.Errorf("expected Etag %q on 304 response, got %q", etag, got)
	}
	if resp.StatusCode != http.StatusNotModified {
		t.Errorf("expected status %d, got %d", http.StatusNotModified, resp.StatusCode)
	}
}

// waitForTask runs WaitForTaskMonitor and fails the test if it does not return.
func waitForTask(ctx context.Context, t *testing.T, client *APIClient, taskChan chan<- *schemas.Task) (*http.Response, error) {
	t.Helper()
	type result struct {
		resp *http.Response
		err  error
	}
	done := make(chan result, 1)
	go func() {
		resp, err := schemas.WaitForTaskMonitor(ctx, client, time.Millisecond, &schemas.TaskMonitorInfo{TaskMonitor: "/monitor"}, taskChan)
		done <- result{resp, err}
	}()
	select {
	case r := <-done:
		return r.resp, r.err
	case <-time.After(5 * time.Second):
		t.Fatal("WaitForTaskMonitor did not return after the context was done")
		return nil, nil
	}
}

// TestWaitForTaskMonitorAborts verifies that WaitForTaskMonitor returns when the
// context passed to it, or the client's own context, is done, whatever it is
// waiting for at that time.
func TestWaitForTaskMonitorAborts(t *testing.T) {
	for _, tc := range []struct {
		name  string
		stall string // the part of the response that the service does not finish
		// unread passes a task channel that nothing reads.
		unread bool
	}{
		{"headers", "headers", false},
		{"body", "body", false},
		{"body, unread channel", "body", true},
		{"unread channel", "", true},
		{"next poll", "", false},
	} {
		for _, source := range []string{"argument", "client"} {
			tc, source := tc, source // to support older go versions
			t.Run(tc.name+", "+source, func(t *testing.T) {
				t.Parallel()
				polling := make(chan struct{})
				release := make(chan struct{})
				ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path != "/monitor" {
						fmt.Fprint(w, "{}")
						return
					}
					if tc.stall == "headers" {
						close(polling)
						<-release
						return
					}
					w.Header().Set("Retry-After", "60")
					w.WriteHeader(http.StatusAccepted)
					if tc.stall == "body" {
						fmt.Fprint(w, `{"TaskState":`)
						w.(http.Flusher).Flush()
						close(polling)
						<-release
						return
					}
					fmt.Fprint(w, `{"TaskState":"Running"}`)
					close(polling)
				}))
				defer ts.Close()
				defer close(release)

				client, err := Connect(ClientConfig{Endpoint: ts.URL})
				if err != nil {
					t.Fatalf("connect failed: %v", err)
				}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				waitCtx := ctx
				if source == "client" {
					client = client.WithContext(ctx)
					waitCtx = context.Background()
				}
				var taskChan chan *schemas.Task
				if tc.unread {
					taskChan = make(chan *schemas.Task)
				}
				go func() {
					<-polling
					// Let the client get to the point where it waits. If it
					// is slower, the context ends an earlier step instead.
					time.Sleep(50 * time.Millisecond)
					cancel()
				}()

				resp, err := waitForTask(waitCtx, t, client, taskChan)
				schemas.DeferredCleanupHTTPResponse(resp)
				if !errors.Is(err, context.Canceled) {
					t.Errorf("expected the context error, got %v", err)
				}
			})
		}
	}
}

// TestWaitForTaskMonitorResponseOutlivesContext verifies that the body of the
// final response can be read after the context passed to WaitForTaskMonitor is
// done, as a caller does that defers cancel and returns the response.
func TestWaitForTaskMonitorResponseOutlivesContext(t *testing.T) {
	release := make(chan struct{})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "{")
		if r.URL.Path == "/monitor" {
			w.(http.Flusher).Flush()
			<-release
		}
		fmt.Fprint(w, "}")
	}))
	defer ts.Close()

	client, err := Connect(ClientConfig{Endpoint: ts.URL})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	resp, err := waitForTask(ctx, t, client, nil)
	cancel()
	close(release)
	if err != nil {
		t.Fatalf("expected the task to complete, got %v", err)
	}
	defer schemas.DeferredCleanupHTTPResponse(resp)
	if body, err := io.ReadAll(resp.Body); err != nil || string(body) != "{}" {
		t.Errorf("unexpected body %q, error %v", body, err)
	}
}

// TestGetWithContextAlreadyDone verifies that no request is sent for a context
// that is done before the call.
func TestGetWithContextAlreadyDone(t *testing.T) {
	ts, reset, methods := recordingServer(nil)
	defer ts.Close()
	client, err := Connect(ClientConfig{Endpoint: ts.URL})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	reset()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for i := 0; i < 50; i++ {
		resp, err := client.GetWithContext(ctx, "/redfish/v1/")
		schemas.DeferredCleanupHTTPResponse(resp)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected the context error, got %v", err)
		}
	}
	if got := methods(http.MethodGet); len(got) != 0 {
		t.Errorf("expected no request, got %d", len(got))
	}
}

// TestGetWithContextWhileQueued verifies that the context also ends the wait for
// a request slot, which another request may hold for a long time.
func TestGetWithContextWhileQueued(t *testing.T) {
	ts := newSessionServer()
	defer ts.Close()
	client, err := Connect(ClientConfig{Endpoint: ts.URL, MaxConcurrentRequests: 1})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	client.sem <- true
	defer client.releaseSemaphore()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	resp, err := client.GetWithContext(ctx, "/redfish/v1/")
	schemas.DeferredCleanupHTTPResponse(resp)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expected the context error, got %v", err)
	}
}

func TestClientRunRawRequestNoURL(t *testing.T) {
	client := APIClient{sem: make(chan bool, 1)}

	_, err := client.runRawRequest("", "", nil, "") //nolint:bodyclose
	if err == nil {
		t.Error("Request without relative path should have failed")
	}

	if err.Error() != "unable to execute request, no target provided" {
		t.Errorf("Unexpected error response: %s", err.Error())
	}
}

// TestConnectLeavesDefaultTransportTLSConfigAlone verifies that building the
// default HTTP client does not mutate the tls.Config held by
// http.DefaultTransport. Programs that install their own config there (a custom
// root CA pool, for example) would otherwise have InsecureSkipVerify turned on
// under them, and concurrent Connect calls would race on the shared config.
func TestConnectLeavesDefaultTransportTLSConfigAlone(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("{}")) //nolint
	}))
	defer ts.Close()

	defaultTransport := http.DefaultTransport.(*http.Transport)
	original := defaultTransport.TLSClientConfig
	defer func() { defaultTransport.TLSClientConfig = original }()

	shared := &tls.Config{MinVersion: tls.VersionTLS12}
	defaultTransport.TLSClientConfig = shared

	// No HTTPClient, so gofish builds its own transport seeded from the default.
	_, err := Connect(ClientConfig{Endpoint: ts.URL, Insecure: true})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	if shared.InsecureSkipVerify {
		t.Error("InsecureSkipVerify was set on http.DefaultTransport's tls.Config")
	}
	if len(shared.NextProtos) != 0 {
		t.Errorf("NextProtos on http.DefaultTransport's tls.Config was modified: %v", shared.NextProtos)
	}
}

// autoExpandServiceRoot is a minimal ServiceRoot advertising all three $expand
// dialects, $levels support, and a MaxLevels cap - enough to exercise every
// branch of AutoExpand/AutoExpandLevels.
const autoExpandServiceRoot = `{
	"ProtocolFeaturesSupported": {
		"ExpandQuery": {
			"ExpandAll": true,
			"Levels": true,
			"Links": true,
			"MaxLevels": 2,
			"NoLinks": true
		}
	}
}`

func connectWithAutoExpand(t *testing.T, body string, levels uint) *APIClient {
	t.Helper()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(body)) //nolint
	}))
	t.Cleanup(ts.Close)

	client, err := Connect(ClientConfig{
		Endpoint:         ts.URL,
		Insecure:         true,
		AutoExpand:       true,
		AutoExpandLevels: levels,
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	return client
}

// TestAutoExpandLevelsAppliesLevelsWhenAdvertised asks for a level-2 expand
// against a service that advertises Levels support up to MaxLevels 2: the
// built collection query should carry both $expand and $levels.
func TestAutoExpandLevelsAppliesLevelsWhenAdvertised(t *testing.T) {
	client := connectWithAutoExpand(t, autoExpandServiceRoot, 2)

	query := schemas.BuildQuery(client, "/redfish/v1/Chassis", true)
	if !strings.Contains(query, "$expand=.") {
		t.Errorf("expected $expand=. in query, got %q", query)
	}
	if !strings.Contains(query, "$levels=2") {
		t.Errorf("expected $levels=2 in query, got %q", query)
	}
}

// TestAutoExpandLevelsClampsToMaxLevels asks for a level deeper than the
// service's advertised MaxLevels: the built query should be clamped down to
// MaxLevels rather than requesting a depth the service didn't advertise.
func TestAutoExpandLevelsClampsToMaxLevels(t *testing.T) {
	client := connectWithAutoExpand(t, autoExpandServiceRoot, 5)

	query := schemas.BuildQuery(client, "/redfish/v1/Chassis", true)
	if !strings.Contains(query, "$levels=2") {
		t.Errorf("expected $levels clamped to MaxLevels=2, got %q", query)
	}
}

// TestAutoExpandLevelsIgnoredWithoutLevelsSupport asks for a level-2 expand
// against a service that supports $expand but not $levels: the built query
// should carry $expand alone, with no $levels term.
func TestAutoExpandLevelsIgnoredWithoutLevelsSupport(t *testing.T) {
	const body = `{
		"ProtocolFeaturesSupported": {
			"ExpandQuery": {"NoLinks": true}
		}
	}`

	client := connectWithAutoExpand(t, body, 2)

	query := schemas.BuildQuery(client, "/redfish/v1/Chassis", true)
	if !strings.Contains(query, "$expand=.") {
		t.Errorf("expected $expand=. in query, got %q", query)
	}
	if strings.Contains(query, "$levels") {
		t.Errorf("expected no $levels in query since the service doesn't support it, got %q", query)
	}
}

// TestAutoExpandLevelsBoundsConversion asks for a nonsensical depth against a
// service that advertises $levels without the MaxLevels the spec requires, so
// nothing clamps it. The depth must still come out positive rather than
// wrapping negative on the way to an int.
func TestAutoExpandLevelsBoundsConversion(t *testing.T) {
	const body = `{
		"ProtocolFeaturesSupported": {
			"ExpandQuery": {"NoLinks": true, "Levels": true}
		}
	}`

	client := connectWithAutoExpand(t, body, math.MaxUint)

	query := schemas.BuildQuery(client, "/redfish/v1/Chassis", true)
	if !strings.Contains(query, "$levels=2147483647") {
		t.Errorf("expected $levels bounded to MaxInt32, got %q", query)
	}
}

// TestConcurrentConnectNoTLSConfigRace exercises the same shared-config path
// from several goroutines so `go test -race` catches a regression.
func TestConcurrentConnectNoTLSConfigRace(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("{}")) //nolint
	}))
	defer ts.Close()

	defaultTransport := http.DefaultTransport.(*http.Transport)
	original := defaultTransport.TLSClientConfig
	defer func() { defaultTransport.TLSClientConfig = original }()

	defaultTransport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := Connect(ClientConfig{Endpoint: ts.URL, Insecure: true}); err != nil {
				t.Errorf("connect failed: %v", err)
			}
		}()
	}
	wg.Wait()
}

// sessionHandler serves a service root with a session service, so a client
// can log in with a username and password and later log out.
var sessionHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/redfish/v1/SessionService/Sessions":
		w.Header().Set("X-Auth-Token", "token")
		w.Header().Set("Location", "/redfish/v1/SessionService/Sessions/1")
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, "{}")
	case r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	case r.URL.Path == "/redfish/v1/" || r.URL.Path == "/redfish/v1":
		fmt.Fprint(w, `{"@odata.id":"/redfish/v1/","Links":{"Sessions":{"@odata.id":"/redfish/v1/SessionService/Sessions"}}}`)
	default:
		fmt.Fprint(w, "{}")
	}
})

// newSessionServer starts a server that uses sessionHandler.
func newSessionServer() *httptest.Server {
	return httptest.NewServer(sessionHandler)
}

// newConnCountingServer starts a server that uses sessionHandler and counts
// the TCP connections it accepts, so a test can tell whether a request reused
// an idle keep-alive connection or had to open a new one. The server counts a
// connection before it serves any request on it, so the count is current
// once a response has been received.
func newConnCountingServer() (ts *httptest.Server, accepted func() int32) {
	var n atomic.Int32
	ts = httptest.NewUnstartedServer(sessionHandler)
	ts.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			n.Add(1)
		}
	}
	ts.Start()
	return ts, n.Load
}

// getAndDrain sends a GET through client and reads and closes the response,
// which returns a keep-alive connection to the idle pool.
func getAndDrain(t *testing.T, client *APIClient, url string) {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatalf("GET %s failed: %v", url, err)
	}
	schemas.DeferredCleanupHTTPResponse(resp)
}

// runConcurrently calls fn from several goroutines, n times each, while
// logout runs once in another goroutine.
func runConcurrently(logout func(), fn func(), n int) {
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < n; j++ {
				fn()
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		logout()
	}()
	wg.Wait()
}

// TestLogoutConcurrentWithRequests verifies that Logout can run while other
// goroutines are sending requests and reading the session.
func TestLogoutConcurrentWithRequests(t *testing.T) {
	ts := newSessionServer()
	defer ts.Close()

	client, err := Connect(ClientConfig{
		Endpoint: ts.URL, Username: "user", Password: "pass",
		HTTPClient: ts.Client(), MaxConcurrentRequests: 4,
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	runConcurrently(client.Logout, func() {
		resp, err := client.Get("/redfish/v1/Systems")
		if err == nil {
			schemas.DeferredCleanupHTTPResponse(resp)
		}
		_, _ = client.GetSession()
	}, 30)
}

// TestLogoutCancelledContextConcurrentWithRequests verifies that Logout on a
// client whose context was cancelled does not modify the context that other
// goroutines are using.
func TestLogoutCancelledContextConcurrentWithRequests(t *testing.T) {
	ts := newSessionServer()
	defer ts.Close()

	ctx, cancel := context.WithCancel(context.Background())
	client, err := ConnectContext(ctx, ClientConfig{
		Endpoint: ts.URL, Username: "user", Password: "pass",
		HTTPClient: ts.Client(),
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	cancel()

	runConcurrently(client.Logout, func() {
		resp, err := client.Get("/redfish/v1/Systems")
		if err == nil {
			schemas.DeferredCleanupHTTPResponse(resp)
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("expected context.Canceled from a cancelled client, got %v", err)
		}
	}, 50)

	if _, err := client.GetSession(); err == nil {
		t.Error("expected the session to be deleted despite the cancelled context")
	}
}

// TestLogoutClearsSessionOnClones verifies that Logout through a WithContext
// copy is visible to the original client, since both share the session.
func TestLogoutClearsSessionOnClones(t *testing.T) {
	ts := newSessionServer()
	defer ts.Close()

	client, err := Connect(ClientConfig{
		Endpoint: ts.URL, Username: "user", Password: "pass", HTTPClient: ts.Client(),
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	if _, err := client.GetSession(); err != nil {
		t.Fatalf("expected a session before logout: %v", err)
	}

	client.WithContext(context.Background()).Logout()

	if _, err := client.GetSession(); err == nil {
		t.Error("expected no session after logout through a copy")
	}
}

// recordingServer is a service root that records every request so tests can
// assert which methods and paths Logout issues. If onDelete is not nil, it runs
// before a DELETE is answered. reset and methods read the record under its lock.
func recordingServer(onDelete func(r *http.Request)) (ts *httptest.Server, reset func(), methods func(method string) []string) {
	var mu sync.Mutex
	var got []string
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, r.Method+" "+r.URL.Path)
		mu.Unlock()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/redfish/v1/SessionService/Sessions":
			w.Header().Set("X-Auth-Token", "token")
			w.Header().Set("Location", "/redfish/v1/SessionService/Sessions/1")
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, "{}")
		case r.Method == http.MethodDelete:
			if onDelete != nil {
				onDelete(r)
			}
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/redfish/v1/" || r.URL.Path == "/redfish/v1":
			fmt.Fprint(w, `{"@odata.id":"/redfish/v1/","Links":{"Sessions":{"@odata.id":"/redfish/v1/SessionService/Sessions"}}}`)
		default:
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, "{}")
		}
	}))
	reset = func() {
		mu.Lock()
		defer mu.Unlock()
		got = nil
	}
	methods = func(method string) []string {
		mu.Lock()
		defer mu.Unlock()
		var out []string
		for _, r := range got {
			if strings.HasPrefix(r, method+" ") {
				out = append(out, r)
			}
		}
		return out
	}
	return ts, reset, methods
}

// TestLogoutWithoutSessionDoesNotDelete verifies that Logout does not send a
// DELETE when the client has no session to tear down, including BasicAuth
// and a reused token with an empty session ID. Which idle connections
// Logout closes is covered by TestLogoutKeepsSharedHTTPClientConnections
// and TestLogoutClosesOwnHTTPClientConnections.
//
// This only observes that no DELETE reaches the service. A DELETE of an
// empty session URL is already rejected locally by runRequestWithHeaders,
// so the test would still pass if Logout called DeleteSession("") instead
// of returning early.
func TestLogoutWithoutSessionDoesNotDelete(t *testing.T) {
	tests := []struct {
		name   string
		config func(endpoint string, httpClient *http.Client) ClientConfig
	}{
		{
			name: "basic auth",
			config: func(endpoint string, httpClient *http.Client) ClientConfig {
				return ClientConfig{
					Endpoint: endpoint, Username: "user", Password: "pass",
					BasicAuth: true, HTTPClient: httpClient,
				}
			},
		},
		{
			name: "token with empty session ID",
			config: func(endpoint string, httpClient *http.Client) ClientConfig {
				return ClientConfig{
					Endpoint: endpoint, HTTPClient: httpClient,
					Session: &Session{ID: "", Token: "tok"},
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts, reset, methods := recordingServer(nil)
			defer ts.Close()

			client, err := Connect(tt.config(ts.URL, ts.Client()))
			if err != nil {
				t.Fatalf("connect failed: %v", err)
			}
			reset()

			client.Logout()

			if deletes := methods(http.MethodDelete); len(deletes) != 0 {
				t.Errorf("Logout sent unexpected DELETE requests: %v", deletes)
			}
		})
	}
}

// TestLogoutSessionSendsOneDelete verifies that Logout of a session-based
// client sends exactly one DELETE to the session URL.
func TestLogoutSessionSendsOneDelete(t *testing.T) {
	ts, reset, methods := recordingServer(nil)
	defer ts.Close()

	client, err := Connect(ClientConfig{
		Endpoint: ts.URL, Username: "user", Password: "pass", HTTPClient: ts.Client(),
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	reset()

	client.Logout()

	if _, err := client.GetSession(); err == nil {
		t.Error("expected no session after logout")
	}
	deletes := methods(http.MethodDelete)
	if len(deletes) != 1 || deletes[0] != "DELETE /redfish/v1/SessionService/Sessions/1" {
		t.Errorf("expected one DELETE of the session, got %v", deletes)
	}
}

// TestLogoutClearsSessionOn404 verifies that Logout clears the session when
// the service answers the DELETE with 404, because the session is already
// gone. A later Logout must not send another DELETE.
func TestLogoutClearsSessionOn404(t *testing.T) {
	var mu sync.Mutex
	var deletes []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/redfish/v1/SessionService/Sessions":
			w.Header().Set("X-Auth-Token", "token")
			w.Header().Set("Location", "/redfish/v1/SessionService/Sessions/1")
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, "{}")
		case r.Method == http.MethodDelete:
			mu.Lock()
			deletes = append(deletes, r.Method+" "+r.URL.Path)
			mu.Unlock()
			w.WriteHeader(http.StatusNotFound)
		default:
			fmt.Fprint(w, `{"@odata.id":"/redfish/v1/","Links":{"Sessions":{"@odata.id":"/redfish/v1/SessionService/Sessions"}}}`)
		}
	}))
	defer ts.Close()

	client, err := Connect(ClientConfig{
		Endpoint: ts.URL, Username: "user", Password: "pass", HTTPClient: ts.Client(),
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	client.Logout()

	if _, err := client.GetSession(); err == nil {
		t.Error("expected the session to be cleared after a 404 DELETE")
	}

	client.Logout()

	mu.Lock()
	defer mu.Unlock()
	if len(deletes) != 1 || deletes[0] != "DELETE /redfish/v1/SessionService/Sessions/1" {
		t.Errorf("expected one DELETE of the session, got %v", deletes)
	}
}

// TestLogoutKeepsSessionOnOtherErrors verifies that Logout preserves the
// session and token when the DELETE fails with a non-404 HTTP error, so a
// later Logout can still retry.
func TestLogoutKeepsSessionOnOtherErrors(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var mu sync.Mutex
			var deletes []string
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodPost && r.URL.Path == "/redfish/v1/SessionService/Sessions":
					w.Header().Set("X-Auth-Token", "token")
					w.Header().Set("Location", "/redfish/v1/SessionService/Sessions/1")
					w.WriteHeader(http.StatusCreated)
					fmt.Fprint(w, "{}")
				case r.Method == http.MethodDelete:
					mu.Lock()
					deletes = append(deletes, r.Method+" "+r.URL.Path)
					mu.Unlock()
					w.WriteHeader(status)
				default:
					fmt.Fprint(w, `{"@odata.id":"/redfish/v1/","Links":{"Sessions":{"@odata.id":"/redfish/v1/SessionService/Sessions"}}}`)
				}
			}))
			defer ts.Close()

			client, err := Connect(ClientConfig{
				Endpoint: ts.URL, Username: "user", Password: "pass", HTTPClient: ts.Client(),
			})
			if err != nil {
				t.Fatalf("connect failed: %v", err)
			}

			client.Logout()

			auth, err := client.GetSession()
			if err != nil {
				t.Fatalf("expected session to remain after %d DELETE, got error: %v", status, err)
			}
			if auth.Token != "token" || auth.ID != "/redfish/v1/SessionService/Sessions/1" {
				t.Errorf("unexpected auth after %d DELETE: %+v", status, auth)
			}

			client.Logout()

			mu.Lock()
			defer mu.Unlock()
			if len(deletes) != 2 {
				t.Errorf("expected two DELETE attempts after %d, got %v", status, deletes)
			}
		})
	}
}

// TestLogoutKeepsSharedHTTPClientConnections verifies that Logout leaves the
// idle connections of a caller-supplied HTTP client open. A service that
// monitors many BMCs may share one HTTP client between their APIClients, and
// closing its pool on every Logout makes every other BMC reconnect.
func TestLogoutKeepsSharedHTTPClientConnections(t *testing.T) {
	tests := []struct {
		name      string
		basicAuth bool
	}{
		{name: "session"},
		{name: "basic auth", basicAuth: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loggingOut := newSessionServer()
			defer loggingOut.Close()
			other, accepted := newConnCountingServer()
			defer other.Close()

			shared := &http.Client{Transport: &http.Transport{}}
			defer shared.CloseIdleConnections()
			connect := func(endpoint string, basicAuth bool) *APIClient {
				client, err := Connect(ClientConfig{
					Endpoint: endpoint, Username: "user", Password: "pass", BasicAuth: basicAuth,
					HTTPClient: shared, ReuseConnections: true, NoModifyTransport: true,
				})
				if err != nil {
					t.Fatalf("connect to %s failed: %v", endpoint, err)
				}
				return client
			}
			client := connect(loggingOut.URL, tt.basicAuth)
			otherClient := connect(other.URL, true)
			before := accepted()

			client.Logout()
			getAndDrain(t, otherClient, "/redfish/v1/Systems")

			if opened := accepted() - before; opened != 0 {
				t.Errorf("Logout closed the shared client's idle connection to another service: %d new connection(s) opened", opened)
			}
		})
	}
}

// TestLogoutClosesOwnHTTPClientConnections verifies that Logout still closes
// the idle connections of an HTTP client that gofish built itself, so a
// client that is dropped after Logout does not keep sockets open until they
// time out.
func TestLogoutClosesOwnHTTPClientConnections(t *testing.T) {
	tests := []struct {
		name      string
		basicAuth bool
	}{
		{name: "session"},
		{name: "basic auth", basicAuth: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts, accepted := newConnCountingServer()
			defer ts.Close()

			client, err := Connect(ClientConfig{
				Endpoint: ts.URL, Username: "user", Password: "pass", BasicAuth: tt.basicAuth,
				ReuseConnections: true,
			})
			if err != nil {
				t.Fatalf("connect failed: %v", err)
			}
			defer client.HTTPClient.CloseIdleConnections()

			client.Logout()
			before := accepted()
			getAndDrain(t, client, "/redfish/v1/Systems")

			if opened := accepted() - before; opened != 1 {
				t.Errorf("expected Logout to close the idle connection so the next request opens one, got %d new connection(s)", opened)
			}
		})
	}
}

// TestCloneWithSessionLogoutKeepsParentConnections verifies that logging out
// a clone created by CloneWithSession leaves the parent's idle connections
// open. The clone shares the parent's HTTP client, so closing its pool would
// make the parent reconnect.
func TestCloneWithSessionLogoutKeepsParentConnections(t *testing.T) {
	ts, accepted := newConnCountingServer()
	defer ts.Close()

	client, err := Connect(ClientConfig{
		Endpoint: ts.URL, Username: "user", Password: "pass",
		BasicAuth: true, ReuseConnections: true,
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	defer client.HTTPClient.CloseIdleConnections()

	clone, err := client.CloneWithSession()
	if err != nil {
		t.Fatalf("clone failed: %v", err)
	}

	clone.Logout()
	before := accepted()
	getAndDrain(t, client, "/redfish/v1/Systems")

	if opened := accepted() - before; opened != 0 {
		t.Errorf("clone Logout closed the parent's idle connection: %d new connection(s) opened", opened)
	}
}

// TestCloneWithSessionWithoutCredentials verifies that cloning a client that
// has no credentials, such as one from ConnectDefault, returns an error.
func TestCloneWithSessionWithoutCredentials(t *testing.T) {
	ts, _, _ := recordingServer(nil)
	defer ts.Close()

	client, err := ConnectDefault(ts.URL)
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	if clone, err := client.CloneWithSession(); err == nil {
		clone.Logout()
		t.Error("expected an error cloning a client without credentials")
	}
}

// TestCloneWithSessionConcurrentWithLogout verifies that CloneWithSession can
// run while Logout clears the session of the client being cloned. A session
// client has no stored username, so every clone attempt must fail: with
// "already has a session" before Logout, or with a credentials error after.
func TestCloneWithSessionConcurrentWithLogout(t *testing.T) {
	ts, reset, methods := recordingServer(nil)
	defer ts.Close()

	client, err := Connect(ClientConfig{
		Endpoint: ts.URL, Username: "user", Password: "pass", HTTPClient: ts.Client(),
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	reset()

	runConcurrently(client.Logout, func() {
		clone, err := client.CloneWithSession()
		if err == nil {
			clone.Logout()
			t.Error("CloneWithSession unexpectedly succeeded on a session client")
		}
	}, 5)

	// Logout has finished, so a further clone must also fail and must not
	// POST empty credentials to the session service.
	if clone, err := client.CloneWithSession(); err == nil {
		clone.Logout()
		t.Error("CloneWithSession unexpectedly succeeded after Logout")
	}
	if posts := methods(http.MethodPost); len(posts) != 0 {
		t.Errorf("CloneWithSession posted empty credentials: %v", posts)
	}
}

// TestCloneWithSessionTokenOnly verifies that a client holding only a token
// and an empty session ID cannot be cloned into a new session, and does not
// POST empty credentials to the session service.
func TestCloneWithSessionTokenOnly(t *testing.T) {
	ts, reset, methods := recordingServer(nil)
	defer ts.Close()

	client, err := Connect(ClientConfig{
		Endpoint: ts.URL, HTTPClient: ts.Client(),
		Session: &Session{ID: "", Token: "tok"},
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	reset()

	if clone, err := client.CloneWithSession(); err == nil {
		clone.Logout()
		t.Fatal("expected an error cloning a token-only client")
	}
	if posts := methods(http.MethodPost); len(posts) != 0 {
		t.Errorf("CloneWithSession posted empty credentials: %v", posts)
	}
}

// TestCloneWithSessionAfterLogout verifies that a session client cannot be
// cloned after Logout. CreateSession does not keep the username and
// password, and Logout only clears the session and token.
func TestCloneWithSessionAfterLogout(t *testing.T) {
	ts, reset, methods := recordingServer(nil)
	defer ts.Close()

	client, err := Connect(ClientConfig{
		Endpoint: ts.URL, Username: "user", Password: "pass", HTTPClient: ts.Client(),
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	client.Logout()
	reset()

	if clone, err := client.CloneWithSession(); err == nil {
		clone.Logout()
		t.Fatal("expected an error cloning a client after Logout")
	}
	if posts := methods(http.MethodPost); len(posts) != 0 {
		t.Errorf("CloneWithSession posted empty credentials: %v", posts)
	}
}

// TestCloneWithSessionFromBasicAuth verifies that a basic-auth client, which
// stores a username, can be cloned into a session client.
func TestCloneWithSessionFromBasicAuth(t *testing.T) {
	ts, reset, methods := recordingServer(nil)
	defer ts.Close()

	client, err := Connect(ClientConfig{
		Endpoint: ts.URL, Username: "user", Password: "pass",
		BasicAuth: true, HTTPClient: ts.Client(),
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	reset()

	clone, err := client.CloneWithSession()
	if err != nil {
		t.Fatalf("expected to clone a basic-auth client: %v", err)
	}
	defer clone.Logout()

	if _, err := clone.GetSession(); err != nil {
		t.Fatalf("expected the clone to have a session: %v", err)
	}
	if _, err := client.GetSession(); err == nil {
		t.Error("expected the original basic-auth client to still have no session")
	}
	if posts := methods(http.MethodPost); len(posts) != 1 || posts[0] != "POST /redfish/v1/SessionService/Sessions" {
		t.Errorf("expected one POST to create a session, got %v", posts)
	}
}

// TestLogoutClientWithoutLocksOrContext verifies that Logout does not panic on
// a client built without a context or auth lock.
func TestLogoutClientWithoutLocksOrContext(t *testing.T) {
	tests := []struct {
		name string
		ctx  context.Context
		mu   *sync.RWMutex
	}{
		{name: "nil auth lock", ctx: context.Background()},
		{name: "nil context", mu: new(sync.RWMutex)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts, _, methods := recordingServer(nil)
			defer ts.Close()

			client := &APIClient{
				ctx:        tt.ctx,
				endpoint:   ts.URL,
				HTTPClient: ts.Client(),
				sem:        make(chan bool, 1),
				authMu:     tt.mu,
				auth:       &schemas.AuthToken{Session: "/redfish/v1/SessionService/Sessions/1", Token: "token"},
			}
			client.Service = &Service{}
			client.Service.SetClient(client)

			client.Logout()

			if _, err := client.GetSession(); err == nil {
				t.Error("expected no session after logout")
			}
			if deletes := methods(http.MethodDelete); len(deletes) != 1 {
				t.Errorf("expected one DELETE of the session, got %v", deletes)
			}
		})
	}
}

// TestConcurrentLogoutSendsOneDelete verifies that a client and its copy
// logging out at the same time delete the shared session only once.
func TestConcurrentLogoutSendsOneDelete(t *testing.T) {
	ts, reset, methods := recordingServer(func(*http.Request) {
		time.Sleep(50 * time.Millisecond)
	})
	defer ts.Close()

	client, err := Connect(ClientConfig{
		Endpoint: ts.URL, Username: "user", Password: "pass", HTTPClient: ts.Client(),
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	reset()

	var wg sync.WaitGroup
	for _, c := range []*APIClient{client, client.WithContext(context.Background())} {
		wg.Add(1)
		go func(c *APIClient) {
			defer wg.Done()
			c.Logout()
		}(c)
	}
	wg.Wait()

	if deletes := methods(http.MethodDelete); len(deletes) != 1 {
		t.Errorf("expected one DELETE of the session, got %v", deletes)
	}
}

// TestLogoutContextCancelledDuringDelete verifies that cancelling the client
// context while Logout is deleting the session does not abort the DELETE.
func TestLogoutContextCancelledDuringDelete(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ts, _, _ := recordingServer(func(*http.Request) {
		cancel()
		time.Sleep(100 * time.Millisecond)
	})
	defer ts.Close()

	client, err := ConnectContext(ctx, ClientConfig{
		Endpoint: ts.URL, Username: "user", Password: "pass", HTTPClient: ts.Client(),
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	client.Logout()

	if _, err := client.GetSession(); err == nil {
		t.Error("expected the session to be deleted despite the cancelled context")
	}
}

// TestLogoutUnresponsiveService verifies that Logout gives up on a service
// that never answers the DELETE instead of blocking forever.
func TestLogoutUnresponsiveService(t *testing.T) {
	release := make(chan struct{})
	ts, _, _ := recordingServer(func(r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	defer ts.Close()
	defer close(release)

	// logoutTimeout is a package-level variable; this test must not use
	// t.Parallel, and neither may any other test that reads it.
	defer func(d time.Duration) { logoutTimeout = d }(logoutTimeout)
	logoutTimeout = 50 * time.Millisecond

	client, err := Connect(ClientConfig{
		Endpoint: ts.URL, Username: "user", Password: "pass", HTTPClient: ts.Client(),
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	done := make(chan struct{})
	go func() {
		client.Logout()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Logout did not return for an unresponsive service")
	}
	if _, err := client.GetSession(); err != nil {
		t.Errorf("expected the session to be kept after a Logout timeout: %v", err)
	}
}

// deleteCounter is an http.RoundTripper that counts the DELETE requests a
// client sends and how many of them were in flight at the same time.
type deleteCounter struct {
	http.RoundTripper

	mu                      sync.Mutex
	sent, active, maxActive int
}

func (d *deleteCounter) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method == http.MethodDelete {
		d.mu.Lock()
		d.sent++
		d.active++
		if d.active > d.maxActive {
			d.maxActive = d.active
		}
		d.mu.Unlock()
		defer func() {
			d.mu.Lock()
			d.active--
			d.mu.Unlock()
		}()
	}
	return d.RoundTripper.RoundTrip(req)
}

// TestConcurrentLogoutUnresponsiveService verifies that WithContext copies
// serialize Logout, so each call against an unresponsive service gets its
// own timeout and issues its own DELETE. The session is kept, so a later
// Logout can retry. The DELETEs are counted in the client, because the
// service may notice that the first one was abandoned only after it has
// received the second.
func TestConcurrentLogoutUnresponsiveService(t *testing.T) {
	// With one slot the request semaphore also keeps the DELETEs apart, but
	// a Logout waiting for it would use up its timeout. With two slots only
	// Logout itself keeps them apart.
	for _, maxRequests := range []int64{1, 2} {
		t.Run(fmt.Sprintf("MaxConcurrentRequests=%d", maxRequests), func(t *testing.T) {
			release := make(chan struct{})
			ts, _, _ := recordingServer(func(r *http.Request) {
				select {
				case <-release:
				case <-r.Context().Done():
				}
			})
			defer ts.Close()
			defer close(release)

			// logoutTimeout is a package-level variable; this test must not use
			// t.Parallel, and neither may any other test that reads it.
			defer func(d time.Duration) { logoutTimeout = d }(logoutTimeout)
			logoutTimeout = 50 * time.Millisecond

			deletes := &deleteCounter{RoundTripper: ts.Client().Transport}
			client, err := Connect(ClientConfig{
				Endpoint: ts.URL, Username: "user", Password: "pass",
				HTTPClient: &http.Client{Transport: deletes}, MaxConcurrentRequests: maxRequests,
			})
			if err != nil {
				t.Fatalf("connect failed: %v", err)
			}

			var wg sync.WaitGroup
			for _, c := range []*APIClient{client, client.WithContext(context.Background())} {
				wg.Add(1)
				go func(c *APIClient) {
					defer wg.Done()
					c.Logout()
				}(c)
			}
			done := make(chan struct{})
			go func() {
				wg.Wait()
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("Logout did not return for an unresponsive service")
			}

			deletes.mu.Lock()
			defer deletes.mu.Unlock()
			if deletes.sent != 2 {
				t.Errorf("expected one DELETE per Logout, got %d", deletes.sent)
			}
			if deletes.maxActive != 1 {
				t.Errorf("expected the DELETEs to run one at a time, got %d at once", deletes.maxActive)
			}
			if _, err := client.GetSession(); err != nil {
				t.Errorf("expected the session to be kept after a Logout timeout: %v", err)
			}
		})
	}
}

// TestConnectDefaultTLSHandshakeTimeout checks that a client built by gofish
// keeps net/http's default TLS handshake timeout when TLSHandshakeTimeout is
// not set, and still honors an explicit value.
func TestConnectDefaultTLSHandshakeTimeout(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("{}")) //nolint
	}))
	defer ts.Close()

	for _, tc := range []struct {
		name     string
		seconds  int
		noModify bool
		want     time.Duration
	}{
		{"unset keeps the default", 0, false, http.DefaultTransport.(*http.Transport).TLSHandshakeTimeout},
		{"negative keeps the default", -1, false, http.DefaultTransport.(*http.Transport).TLSHandshakeTimeout},
		{"explicit value is used", 3, false, 3 * time.Second},
		{"explicit value is used with NoModifyTransport", 3, true, 3 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := Connect(ClientConfig{Endpoint: ts.URL, TLSHandshakeTimeout: tc.seconds, NoModifyTransport: tc.noModify})
			if err != nil {
				t.Fatalf("connect failed: %v", err)
			}

			transport, ok := c.HTTPClient.Transport.(*http.Transport)
			if !ok {
				t.Fatalf("unexpected transport type %T", c.HTTPClient.Transport)
			}
			if transport.TLSHandshakeTimeout != tc.want {
				t.Errorf("TLSHandshakeTimeout = %v, want %v", transport.TLSHandshakeTimeout, tc.want)
			}
		})
	}
}

func newDumpServer() *httptest.Server {
	return httptest.NewServer(sessionHandler)
}

func dumpGet(t *testing.T, c *APIClient) {
	t.Helper()
	resp, err := c.Get("/redfish/v1/Systems")
	if err != nil {
		t.Errorf("get failed: %v", err)
		return
	}
	schemas.DeferredCleanupHTTPResponse(resp)
}

// TestDumpWriterConcurrentRequests verifies that requests made from several
// goroutines, through WithContext copies and through a CloneWithSession
// client, can share one dump writer that is not safe for concurrent use, and
// that no dump is lost or mixed.
func TestDumpWriterConcurrentRequests(t *testing.T) {
	ts := newDumpServer()
	defer ts.Close()

	var dump bytes.Buffer
	client, err := Connect(ClientConfig{
		Endpoint: ts.URL, Username: "user", Password: "pass", BasicAuth: true,
		HTTPClient: ts.Client(), DumpWriter: &dump, MaxConcurrentRequests: 8,
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	clone, err := client.CloneWithSession()
	if err != nil {
		t.Fatalf("clone failed: %v", err)
	}
	defer clone.Logout()
	dump.Reset()

	const workers, requests = 8, 20
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c := client.WithContext(context.Background())
			if i%2 == 1 {
				c = clone.WithContext(context.Background())
			}
			for j := 0; j < requests; j++ {
				dumpGet(t, c)
			}
		}(i)
	}
	wg.Wait()

	if got, want := strings.Count(dump.String(), "GET /redfish/v1/Systems HTTP/1.1"), workers*requests; got != want {
		t.Errorf("expected %d request dumps, got %d", want, got)
	}
	if got, want := strings.Count(dump.String(), "HTTP/1.1 200 OK"), workers*requests; got != want {
		t.Errorf("expected %d response dumps, got %d", want, got)
	}
}

// TestSetDumpWriterConcurrentWithRequests verifies that the dump writer can
// be replaced on the client and on its copies while requests are in flight
// on the client, its WithContext copies and a CloneWithSession client.
func TestSetDumpWriterConcurrentWithRequests(t *testing.T) {
	ts := newDumpServer()
	defer ts.Close()

	client, err := Connect(ClientConfig{
		Endpoint: ts.URL, Username: "user", Password: "pass", BasicAuth: true,
		HTTPClient: ts.Client(), MaxConcurrentRequests: 4,
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	clone, err := client.CloneWithSession()
	if err != nil {
		t.Fatalf("clone failed: %v", err)
	}
	defer clone.Logout()

	clients := []*APIClient{client, client.WithContext(context.Background()), clone}
	var wg sync.WaitGroup
	for _, c := range clients {
		wg.Add(1)
		go func(c *APIClient) {
			defer wg.Done()
			for j := 0; j < 30; j++ {
				dumpGet(t, c)
			}
		}(c)
	}
	for _, c := range []*APIClient{client, clone} {
		wg.Add(1)
		go func(c *APIClient) {
			defer wg.Done()
			for j := 0; j < 30; j++ {
				if j%2 == 0 {
					c.SetDumpWriter(io.Discard)
				} else {
					c.SetDumpWriter(nil)
				}
			}
		}(c)
	}
	wg.Wait()
}

// TestSetDumpWriterConcurrentWithCopies verifies that the dump writer can be
// replaced while WithContext and CloneWithSession copy the client.
func TestSetDumpWriterConcurrentWithCopies(t *testing.T) {
	ts := newDumpServer()
	defer ts.Close()

	client, err := Connect(ClientConfig{
		Endpoint: ts.URL, Username: "user", Password: "pass", BasicAuth: true,
		HTTPClient: ts.Client(), MaxConcurrentRequests: 4,
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		for j := 0; j < 50; j++ {
			if j%2 == 0 {
				client.SetDumpWriter(io.Discard)
			} else {
				client.SetDumpWriter(nil)
			}
		}
	}()
	go func() {
		defer wg.Done()
		for j := 0; j < 50; j++ {
			dumpGet(t, client.WithContext(context.Background()))
		}
	}()
	go func() {
		defer wg.Done()
		for j := 0; j < 10; j++ {
			clone, err := client.CloneWithSession()
			if err != nil {
				t.Errorf("clone failed: %v", err)
				return
			}
			clone.Logout()
		}
	}()
	wg.Wait()
}

// writerFunc makes an io.Writer from a function.
type writerFunc func(p []byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// failDumps returns a dump writer that fails with err for each dump that
// starts with prefix: a method for requests, "HTTP/" for responses.
func failDumps(prefix string, err error) io.Writer {
	return writerFunc(func(p []byte) (int, error) {
		if bytes.HasPrefix(p, []byte(prefix)) {
			return 0, err
		}
		return len(p), nil
	})
}

// TestRequestDumpErrorIsReturned verifies that a request whose dump cannot be
// written fails with the writer's error and is not sent to the service.
func TestRequestDumpErrorIsReturned(t *testing.T) {
	ts, reset, methods := recordingServer(nil)
	defer ts.Close()

	client, err := Connect(ClientConfig{Endpoint: ts.URL, HTTPClient: ts.Client()})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	reset()

	errSink := errors.New("sink closed")
	client.SetDumpWriter(failDumps("GET ", errSink))
	resp, err := client.Get("/redfish/v1/Systems")
	schemas.DeferredCleanupHTTPResponse(resp)
	if !errors.Is(err, errSink) {
		t.Errorf("expected the writer error to be wrapped, got %v", err)
	}
	if got := methods(http.MethodGet); len(got) != 0 {
		t.Errorf("expected the request not to be sent, got %v", got)
	}
}

// TestResponseDumpErrorKeepsResult verifies that a response dump that cannot
// be written does not hide the outcome of a request the service has already
// processed.
func TestResponseDumpErrorKeepsResult(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redfish/v1/Systems/1/Actions/ComputerSystem.Reset":
			w.Header().Set("Location", "/redfish/v1/TaskService/Tasks/7")
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprint(w, `{"Id":"7"}`)
		case "/redfish/v1/Missing":
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"error":`+errMsg+`}`)
		default:
			sessionHandler(w, r)
		}
	}))
	defer ts.Close()

	// Connect logs in, so this also covers the response that carries the
	// session token.
	client, err := Connect(ClientConfig{
		Endpoint: ts.URL, Username: "user", Password: "pass", HTTPClient: ts.Client(),
		DumpWriter: failDumps("HTTP/", errors.New("sink closed")),
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	if session, err := client.GetSession(); err != nil || session.Token != "token" {
		t.Errorf("expected the session token to be kept, got %v, error %v", session, err)
	}

	resp, err := client.Post("/redfish/v1/Systems/1/Actions/ComputerSystem.Reset", map[string]string{"ResetType": "On"})
	if err != nil {
		t.Fatalf("expected the accepted POST to succeed, got %v", err)
	}
	defer schemas.DeferredCleanupHTTPResponse(resp)
	if got := resp.Header.Get("Location"); got != "/redfish/v1/TaskService/Tasks/7" {
		t.Errorf("unexpected Location %q", got)
	}
	if body, err := io.ReadAll(resp.Body); err != nil || string(body) != `{"Id":"7"}` {
		t.Errorf("unexpected body %q, error %v", body, err)
	}

	resp, err = client.Get("/redfish/v1/Missing")
	schemas.DeferredCleanupHTTPResponse(resp)
	var rfErr *schemas.Error
	if !errors.As(err, &rfErr) || rfErr.HTTPReturnedStatusCode != http.StatusNotFound {
		t.Errorf("expected the 404 to be returned, got %v", err)
	}
}

// TestLogoutWithFailingDumpWriter verifies that a dump writer that fails, such
// as a file closed before a deferred Logout, does not leave the session open
// on the service or its token in the client.
func TestLogoutWithFailingDumpWriter(t *testing.T) {
	for _, tc := range []struct{ name, prefix string }{
		{"request dump", "DELETE "},
		{"response dump", "HTTP/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ts, _, methods := recordingServer(nil)
			defer ts.Close()

			client, err := Connect(ClientConfig{
				Endpoint: ts.URL, Username: "user", Password: "pass", HTTPClient: ts.Client(),
			})
			if err != nil {
				t.Fatalf("connect failed: %v", err)
			}
			client.SetDumpWriter(failDumps(tc.prefix, errors.New("sink closed")))

			client.Logout()

			got := methods(http.MethodDelete)
			if len(got) != 1 || got[0] != "DELETE /redfish/v1/SessionService/Sessions/1" {
				t.Errorf("expected one DELETE of the session, got %v", got)
			}
			if _, err := client.GetSession(); err == nil {
				t.Error("expected the session to be cleared")
			}
		})
	}
}

// TestBlockedDumpWriter verifies that a dump writer that blocks holds up only
// the requests that are dumped to it: the client can still be copied, given
// another writer, and used through a copy that has no writer.
func TestBlockedDumpWriter(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(client, noDump *APIClient)
	}{
		{"WithContext", func(client, _ *APIClient) { client.WithContext(context.Background()) }},
		{"SetDumpWriter", func(client, _ *APIClient) { client.SetDumpWriter(nil) }},
		{"request without a dump writer", func(_, noDump *APIClient) { dumpGet(t, noDump) }},
		{"Logout without a dump writer", func(_, noDump *APIClient) { noDump.Logout() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ts := newDumpServer()
			defer ts.Close()

			client, err := Connect(ClientConfig{
				Endpoint: ts.URL, Username: "user", Password: "pass", HTTPClient: ts.Client(),
			})
			if err != nil {
				t.Fatalf("connect failed: %v", err)
			}
			noDump := client.WithContext(context.Background())

			var once sync.Once
			blocked, release := make(chan struct{}), make(chan struct{})
			client.SetDumpWriter(writerFunc(func(p []byte) (int, error) {
				once.Do(func() { close(blocked) })
				<-release
				return len(p), nil
			}))

			var wg sync.WaitGroup
			defer wg.Wait()
			defer close(release)
			wg.Add(1)
			go func() {
				defer wg.Done()
				dumpGet(t, client)
			}()
			<-blocked

			done := make(chan struct{})
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer close(done)
				tc.call(client, noDump)
			}()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Error("blocked by a dump writer it does not use")
			}
		})
	}
}

// TestDumpWriterRemovesItself verifies that a dump writer can replace itself
// from inside Write, for example to stop after a number of dumps.
func TestDumpWriterRemovesItself(t *testing.T) {
	ts := newDumpServer()
	defer ts.Close()

	client, err := Connect(ClientConfig{Endpoint: ts.URL, HTTPClient: ts.Client()})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	var dumps atomic.Int32
	client.SetDumpWriter(writerFunc(func(p []byte) (int, error) {
		dumps.Add(1)
		client.SetDumpWriter(nil)
		return len(p), nil
	}))

	done := make(chan struct{})
	go func() {
		defer close(done)
		dumpGet(t, client)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("request did not return after the dump writer removed itself")
	}
	if got := dumps.Load(); got != 1 {
		t.Errorf("expected only the request dump to be written, got %d dumps", got)
	}
}

// redirectingServer answers every request with a redirect to the same path on
// target, as a service does that sends HTTP clients to its HTTPS port.
func redirectingServer(target string, code int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", target+r.URL.Path)
		w.WriteHeader(code)
	}))
}

// TestRedirectThatDropsMethodIsAnError verifies that a write that net/http
// repeats as a GET after a 301 or 302 is reported as an error, because the
// service never received it.
func TestRedirectThatDropsMethodIsAnError(t *testing.T) {
	const uri = "/redfish/v1/Systems/1"
	payload := map[string]string{"AssetTag": "x"}
	writes := map[string]func(c *APIClient) (*http.Response, error){
		http.MethodPost:   func(c *APIClient) (*http.Response, error) { return c.Post(uri, payload) },
		http.MethodPut:    func(c *APIClient) (*http.Response, error) { return c.Put(uri, payload) },
		http.MethodPatch:  func(c *APIClient) (*http.Response, error) { return c.Patch(uri, payload) },
		http.MethodDelete: func(c *APIClient) (*http.Response, error) { return c.Delete(uri) },
	}

	for _, code := range []int{http.StatusMovedPermanently, http.StatusFound} {
		for method, write := range writes {
			t.Run(fmt.Sprintf("%d %s", code, method), func(t *testing.T) {
				ts, reset, methods := recordingServer(nil)
				defer ts.Close()
				redirect := redirectingServer(ts.URL, code)
				defer redirect.Close()

				// Reads work through the redirect, so connecting succeeds.
				client, err := Connect(ClientConfig{Endpoint: redirect.URL, Username: "user", Password: "pass", BasicAuth: true})
				if err != nil {
					t.Fatalf("connect failed: %v", err)
				}
				reset()

				resp, err := write(client)
				schemas.DeferredCleanupHTTPResponse(resp)
				var rfErr *schemas.Error
				if !errors.As(err, &rfErr) || rfErr.HTTPReturnedStatusCode != code {
					t.Fatalf("expected an error with status %d, got %v", code, err)
				}
				if !strings.Contains(err.Error(), ts.URL) {
					t.Errorf("expected the error to name the redirect target, got %v", err)
				}
				if got := methods(method); len(got) != 0 {
					t.Errorf("expected no %s to reach the service, got %v", method, got)
				}
			})
		}
	}
}

// TestConnectSessionThroughRedirect verifies that Connect does not return a
// client without a session when a redirect drops the POST that creates it.
func TestConnectSessionThroughRedirect(t *testing.T) {
	for _, tc := range []struct {
		code    int
		wantErr bool
	}{
		{http.StatusMovedPermanently, true},
		{http.StatusFound, true},
		{http.StatusTemporaryRedirect, false},
		{http.StatusPermanentRedirect, false},
	} {
		t.Run(fmt.Sprint(tc.code), func(t *testing.T) {
			ts, _, _ := recordingServer(nil)
			defer ts.Close()
			redirect := redirectingServer(ts.URL, tc.code)
			defer redirect.Close()

			client, err := Connect(ClientConfig{Endpoint: redirect.URL, Username: "user", Password: "pass"})
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected connect to fail when the session POST is dropped")
				}
				return
			}
			if err != nil {
				t.Fatalf("connect failed: %v", err)
			}
			if session, err := client.GetSession(); err != nil || session.Token != "token" {
				t.Errorf("expected a session, got %v, error %v", session, err)
			}
		})
	}
}

// TestRedirectSeeOtherIsFollowed verifies that a 303 is not an error. The
// service sends it after it has processed the request, to point at the result.
func TestRedirectSeeOtherIsFollowed(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost:
			http.Redirect(w, r, "/redfish/v1/Result", http.StatusSeeOther)
		case r.URL.Path == "/redfish/v1/Result":
			fmt.Fprint(w, `{"@odata.id":"/redfish/v1/Result"}`)
		default:
			fmt.Fprint(w, "{}")
		}
	}))
	defer ts.Close()

	client, err := Connect(ClientConfig{Endpoint: ts.URL})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	resp, err := client.Post("/redfish/v1/Action", nil)
	if err != nil {
		t.Fatalf("expected the 303 to be followed, got %v", err)
	}
	defer schemas.DeferredCleanupHTTPResponse(resp)
	if body, err := io.ReadAll(resp.Body); err != nil || string(body) != `{"@odata.id":"/redfish/v1/Result"}` {
		t.Errorf("unexpected body %q, error %v", body, err)
	}
}

// TestRedirectMethodKeptByCheckRedirect verifies that a write is accepted if the
// caller's HTTP client keeps its method when it follows the redirect.
func TestRedirectMethodKeptByCheckRedirect(t *testing.T) {
	ts, _, methods := recordingServer(nil)
	defer ts.Close()
	redirect := redirectingServer(ts.URL, http.StatusFound)
	defer redirect.Close()

	client, err := Connect(ClientConfig{Endpoint: redirect.URL, HTTPClient: &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			req.Method = via[0].Method
			return nil
		},
	}})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	if _, err := client.Delete("/redfish/v1/Systems/1"); err != nil {
		t.Errorf("expected the DELETE to succeed, got %v", err)
	}
	if got := methods(http.MethodDelete); len(got) != 1 {
		t.Errorf("expected one DELETE to reach the service, got %v", got)
	}
}

// TestCustomRoundTripperWithoutRequest verifies that a response from a caller's
// RoundTripper that leaves Response.Request unset is accepted.
func TestCustomRoundTripperWithoutRequest(t *testing.T) {
	client, err := Connect(ClientConfig{
		Endpoint: "http://bmc.example",
		HTTPClient: &http.Client{Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		})},
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	resp, err := client.Post("/redfish/v1/Action", nil)
	schemas.DeferredCleanupHTTPResponse(resp)
	if err != nil {
		t.Errorf("expected the POST to succeed, got %v", err)
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestRedirectDetectedWithoutResponseRequest verifies that a dropped write is
// reported if the caller's RoundTripper leaves Response.Request unset.
func TestRedirectDetectedWithoutResponseRequest(t *testing.T) {
	var sent []string
	client, err := Connect(ClientConfig{
		Endpoint: "http://bmc.example",
		HTTPClient: &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
			sent = append(sent, r.Method+" "+r.URL.Scheme)
			resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}"))}
			if r.URL.Scheme == "http" && r.Method != http.MethodGet {
				resp.StatusCode = http.StatusFound
				resp.Header.Set("Location", "https://bmc.example"+r.URL.Path)
			}
			return resp, nil
		})},
	})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	sent = nil

	resp, err := client.Post("/redfish/v1/Action", nil)
	schemas.DeferredCleanupHTTPResponse(resp)
	var rfErr *schemas.Error
	if !errors.As(err, &rfErr) || rfErr.HTTPReturnedStatusCode != http.StatusFound {
		t.Errorf("expected an error with status 302, got %v", err)
	}
	// The GET that would replace the write is of no use, so it is not sent.
	if len(sent) != 1 || sent[0] != "POST http" {
		t.Errorf("expected only the POST to be sent, got %v", sent)
	}
}

// TestRedirectErrorOmitsQuery verifies that the error for a dropped write names
// only the scheme and host it was redirected to. The rest of the URL may hold
// credentials, and errors end up in logs.
func TestRedirectErrorOmitsQuery(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			http.Redirect(w, r, "https://user:userinfosecret@bmc.example/redfish/v1/Action?token=querysecret", http.StatusFound)
			return
		}
		fmt.Fprint(w, "{}")
	}))
	defer ts.Close()

	client, err := Connect(ClientConfig{Endpoint: ts.URL, HTTPClient: &http.Client{
		// Answer the redirect target locally if the client does follow it.
		Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == "bmc.example" {
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody, Request: r}, nil
			}
			return http.DefaultTransport.RoundTrip(r)
		}),
	}})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	resp, err := client.Post("/redfish/v1/Action", nil)
	schemas.DeferredCleanupHTTPResponse(resp)
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "https://bmc.example") || strings.Contains(err.Error(), "secret") {
		t.Errorf("expected only the scheme and host of the target, got %v", err)
	}
}

// TestRedirectCheckRedirectReplacesRequest verifies that a dropped write is
// reported if the caller's CheckRedirect replaces the request, which leaves the
// new one without the redirect response that led to it.
func TestRedirectCheckRedirectReplacesRequest(t *testing.T) {
	ts, _, _ := recordingServer(nil)
	defer ts.Close()
	redirect := redirectingServer(ts.URL, http.StatusFound)
	defer redirect.Close()

	client, err := Connect(ClientConfig{Endpoint: redirect.URL, HTTPClient: &http.Client{
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			replacement := &http.Request{Method: req.Method, URL: req.URL, Header: http.Header{}}
			*req = *replacement.WithContext(req.Context())
			return nil
		},
	}})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	_, err = client.Delete("/redfish/v1/Systems/1")
	var rfErr *schemas.Error
	if !errors.As(err, &rfErr) || rfErr.HTTPReturnedStatusCode != http.StatusFound {
		t.Errorf("expected an error with status 302, got %v", err)
	}
}

// TestRedirectReadMethodChangedByCheckRedirect verifies that a caller's
// CheckRedirect can turn a GET into a HEAD, as no write is lost.
func TestRedirectReadMethodChangedByCheckRedirect(t *testing.T) {
	ts, _, methods := recordingServer(nil)
	defer ts.Close()
	redirect := redirectingServer(ts.URL, http.StatusFound)
	defer redirect.Close()

	client, err := Connect(ClientConfig{Endpoint: redirect.URL, HTTPClient: &http.Client{
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			if req.URL.Path == "/redfish/v1/Systems" {
				req.Method = http.MethodHead
			}
			return nil
		},
	}})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	resp, err := client.Get("/redfish/v1/Systems")
	schemas.DeferredCleanupHTTPResponse(resp)
	if err != nil {
		t.Errorf("expected the request to succeed, got %v", err)
	}
	if got := methods(http.MethodHead); len(got) != 1 {
		t.Errorf("expected one HEAD to reach the service, got %v", got)
	}
}

// TestRedirectWithUnfinishedBody verifies that the error for a dropped write does
// not wait for the rest of the redirect's body.
func TestRedirectWithUnfinishedBody(t *testing.T) {
	release := make(chan struct{})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			fmt.Fprint(w, "{}")
			return
		}
		w.Header().Set("Location", "https://bmc.example/")
		w.WriteHeader(http.StatusFound)
		fmt.Fprint(w, "moved")
		w.(http.Flusher).Flush()
		<-release
	}))
	defer ts.Close()
	defer close(release)

	client, err := Connect(ClientConfig{Endpoint: ts.URL})
	if err != nil {
		t.Fatalf("connect failed: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		resp, err := client.Post("/redfish/v1/Action", nil)
		schemas.DeferredCleanupHTTPResponse(resp)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("expected an error")
		}
	case <-time.After(5 * time.Second):
		t.Error("still waiting for the body of the redirect")
	}
}
