//
// SPDX-License-Identifier: BSD-3-Clause
//

package schemas

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type TaskMonitorInfo struct {
	TaskMonitor string    // URI to poll for task state
	Task        *Task     // optional representation of the task
	RetryAfter  time.Time // optional time after which we should poll
}

func PostObject[T any,
	PT GenericSchemaObjectPointer[T],
](c Client, uri string, payload any, headers map[string]string) (*T, *TaskMonitorInfo, error) {
	return postObjectWithTask[T, PT](c, uri, payload, headers, false)
}

func PostObjectMultipart[T any,
	PT GenericSchemaObjectPointer[T],
](c Client, uri string, payload map[string]io.Reader, headers map[string]string) (*T, *TaskMonitorInfo, error) {
	return postObjectWithTask[T, PT](c, uri, payload, headers, true)
}

// PostWithTask sends a POST request that the service may process
// asynchronously. If isMultipart is set, payload must be a map[string]io.Reader.
//
// A request that is answered with 412 Precondition Failed is sent once more
// without the If-Match header. For a multipart payload that requires every
// reader to be an io.Seeker, such as an *os.File, *bytes.Reader or
// *strings.Reader. Otherwise the 412 is returned.
func PostWithTask(c Client, uri string, payload any, headers map[string]string, isMultipart bool) (*http.Response, *TaskMonitorInfo, error) {
	if isMultipart {
		parts := payload.(map[string]io.Reader)
		return sendWithTask(c, headers, partsRewinder(parts), func() (*http.Response, error) {
			return c.PostMultipartWithHeaders(uri, parts, headers)
		})
	}
	return sendWithTask(c, headers, nil, func() (*http.Response, error) {
		return c.PostWithHeaders(uri, payload, headers)
	})
}

// partsRewinder records the current position of the readers of a multipart
// payload. The function it returns moves them back there, so that the payload
// can be sent again, and reports whether that was possible for all of them.
func partsRewinder(parts map[string]io.Reader) func() bool {
	type position struct {
		seeker io.Seeker
		offset int64
	}
	positions := make([]position, 0, len(parts))
	for _, reader := range parts {
		seeker, ok := reader.(io.Seeker)
		if !ok {
			return func() bool { return false }
		}
		offset, err := seeker.Seek(0, io.SeekCurrent)
		if err != nil { // for example an *os.File that is a pipe
			return func() bool { return false }
		}
		positions = append(positions, position{seeker, offset})
	}
	return func() bool {
		for _, p := range positions {
			if _, err := p.seeker.Seek(p.offset, io.SeekStart); err != nil {
				return false
			}
		}
		return true
	}
}

// sendWithTask runs a mutating request via send and interprets the result as a
// possibly-asynchronous operation. On a 412 Precondition Failed it drops the
// If-Match header and retries once; some BMC implementations (e.g. Dell
// iDRAC10) reject If-Match on these endpoints. If rewind is not nil, it is
// called before the retry to make the payload readable again, and the 412 is
// returned if it reports false. A 202 Accepted response is returned as a
// TaskMonitorInfo; any other success is returned as the raw response for the
// caller to decode.
func sendWithTask(c Client, headers map[string]string, rewind func() bool, send func() (*http.Response, error)) (*http.Response, *TaskMonitorInfo, error) {
	resp, err := send()

	if err != nil && Is412PreconditionFailed(err) && (rewind == nil || rewind()) {
		DeferredCleanupHTTPResponse(resp)
		delete(headers, "If-Match")
		resp, err = send()
	}

	if err != nil {
		defer DeferredCleanupHTTPResponse(resp)
		return nil, nil, err
	}

	if resp.StatusCode == http.StatusAccepted {
		defer DeferredCleanupHTTPResponse(resp)
		return nil, ParseTaskMonitorInfo(c, resp), nil
	}
	return resp, nil, nil
}

func postObjectWithTask[T any,
	PT GenericSchemaObjectPointer[T],
](c Client, uri string, payload any, headers map[string]string, isMultipart bool) (*T, *TaskMonitorInfo, error) {
	resp, taskMonitor, err := PostWithTask(c, uri, payload, headers, isMultipart)
	defer DeferredCleanupHTTPResponse(resp)
	if err != nil || taskMonitor != nil {
		return nil, taskMonitor, err
	}

	entity, err := DecodeGenericEntity[T, PT](c, resp)
	return entity, nil, err
}

func PatchObject[T any,
	PT GenericSchemaObjectPointer[T],
](c Client, uri string, payload any, headers map[string]string) (*T, *TaskMonitorInfo, error) {
	return patchObjectWithTask[T, PT](c, uri, payload, headers)
}

func PatchWithTask(c Client, uri string, payload any, headers map[string]string) (*http.Response, *TaskMonitorInfo, error) {
	return sendWithTask(c, headers, nil, func() (*http.Response, error) {
		return c.PatchWithHeaders(uri, payload, headers)
	})
}

func patchObjectWithTask[T any,
	PT GenericSchemaObjectPointer[T],
](c Client, uri string, payload any, headers map[string]string) (*T, *TaskMonitorInfo, error) {
	resp, taskMonitor, err := PatchWithTask(c, uri, payload, headers)
	defer DeferredCleanupHTTPResponse(resp)
	if err != nil || taskMonitor != nil {
		return nil, taskMonitor, err
	}

	entity, err := DecodeGenericEntity[T, PT](c, resp)
	return entity, nil, err
}

func ParseTaskMonitorInfo(c Client, resp *http.Response) *TaskMonitorInfo {
	// https://www.dmtf.org/sites/default/files/standards/documents/DSP0266_1.23.0.html#asynchronous-operations
	// When a client issues a request that results in a long-running operation,
	// the service returns the HTTP 202 Accepted status code
	// and a Location header that contains a task monitor URI and,
	// optionally, the Retry-After header that defines the amount of time
	// that the client should wait before querying the status of the operation.
	//
	// The 202 Accepted response __should__ include a response body.
	// If a response body is provided,
	// it __shall__ contain a representation of the Task resource that represents the state of the operation.
	taskMonitorInfo := &TaskMonitorInfo{
		TaskMonitor: LocationURI(resp.Header),
	}

	retryAfter, err := ParseRetryAfter(resp.Header.Get("Retry-After"))
	if err == nil {
		taskMonitorInfo.RetryAfter = retryAfter
	}

	// task isn't guaranteed to be returned, so mostly ignore the error
	task := &Task{}
	if err := json.NewDecoder(resp.Body).Decode(task); err == nil || task.ODataID != "" {
		task.SetClient(c)
		taskMonitorInfo.Task = task
	}

	return taskMonitorInfo
}

// minRetryAfter is the shortest wait between two polls that a Retry-After
// header can ask for.
const minRetryAfter = time.Second

// pollDelay returns how long to wait before the next poll. A Retry-After that is
// zero or in the past, for example because the service's clock is behind, must
// not lead to polling without a pause, so the wait is at least minRetryAfter, or
// defaultPollRate if the caller asked for faster polling than that.
func pollDelay(retryAfterHeader string, defaultPollRate time.Duration) time.Duration {
	retryAfter, err := ParseRetryAfter(retryAfterHeader)
	if err != nil {
		return defaultPollRate
	}
	return max(time.Until(retryAfter), min(minRetryAfter, defaultPollRate))
}

// contextGetter is implemented by clients that can end a GET when a context is
// done, such as *gofish.APIClient. It is not part of Client, because adding a
// method there would break other implementations.
type contextGetter interface {
	GetWithContext(ctx context.Context, url string) (*http.Response, error)
}

func getWithContext(ctx context.Context, c Client, uri string) (*http.Response, error) {
	if cg, ok := c.(contextGetter); ok {
		return cg.GetWithContext(ctx, uri)
	}
	return c.Get(uri)
}

// clientContext returns the context of the client that sent the request, if the
// response tells. The context of resp.Request is not used, because a custom
// RoundTripper may have ended that one although the response is valid.
func clientContext(resp *http.Response) context.Context {
	if b, ok := resp.Body.(interface{ ClientContext() context.Context }); ok {
		return b.ClientContext()
	}
	return context.Background()
}

// closeBody closes the response without reading the rest of the body, which the
// service may be slow to send.
func closeBody(resp *http.Response) {
	if resp.Body != nil {
		_ = resp.Body.Close()
	}
}

// waitForNextPoll sends the task in resp, the response to a poll that found the
// task still running, to taskChan and waits until it is time for the next poll.
// It closes the response, and returns an error if ctx or the client's own context
// is done.
func waitForNextPoll(ctx context.Context, c Client, resp *http.Response, defaultPollRate time.Duration, taskChan chan<- *Task) error {
	defer closeBody(resp)
	clientCtx := clientContext(resp)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if clientCtx.Err() != nil {
		return clientCtx.Err()
	}

	if taskChan != nil {
		task := &Task{}
		if err := json.NewDecoder(resp.Body).Decode(task); err == nil || task.ODataID != "" {
			task.SetClient(c)
		} else {
			task = nil // indicate that we're still getting a response
		}
		select {
		case taskChan <- task:
		case <-ctx.Done():
			return ctx.Err()
		case <-clientCtx.Done():
			return clientCtx.Err()
		}
	}

	waitTime := pollDelay(resp.Header.Get("Retry-After"), defaultPollRate)
	DeferredCleanupHTTPResponse(resp)

	select {
	case <-time.After(waitTime):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-clientCtx.Done():
		return clientCtx.Err()
	}
}

// WaitForTaskMonitor polls the task monitor until the task completes and returns
// the final response. It waits as long as the service's Retry-After header asks
// for between polls, or defaultPollRate if there is none. A defaultPollRate that
// is not positive means 10 seconds.
//
// If taskChan is not nil, it receives the Task from every poll that finds the
// task still running, or nil if the response does not contain one. Each send
// waits for the receiver until ctx is done.
//
// It returns when ctx is done. If the client has a GetWithContext method, as
// *gofish.APIClient does, that also aborts a poll in progress, and from the first
// poll on, the client's own context ends the wait as well. The body of the final
// response can still be read after ctx is done.
func WaitForTaskMonitor(ctx context.Context, c Client, defaultPollRate time.Duration, taskMonitor *TaskMonitorInfo, taskChan chan<- *Task) (*http.Response, error) {
	if defaultPollRate <= 0 {
		defaultPollRate = 10 * time.Second
	}

	if taskMonitor == nil {
		return nil, fmt.Errorf("task monitor is nil")
	} else if taskMonitor.TaskMonitor == "" {
		return nil, fmt.Errorf("task monitor URI is missing")
	}

	if time.Now().Before(taskMonitor.RetryAfter) {
		select {
		case <-time.After(time.Until(taskMonitor.RetryAfter)):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	// ctx must not end the final response, which the caller reads after this
	// function has returned, so the polls use a context that can be detached.
	pollCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	detach := context.AfterFunc(ctx, cancel)
	defer detach()

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		resp, err := getWithContext(pollCtx, c, taskMonitor.TaskMonitor)
		if err != nil {
			DeferredCleanupHTTPResponse(resp)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return resp, err
		}

		if resp.StatusCode != http.StatusAccepted {
			// the task monitor is complete, return the raw response
			if !detach() {
				closeBody(resp)
				return nil, ctx.Err()
			}
			return resp, nil
		}

		if err := waitForNextPoll(ctx, c, resp, defaultPollRate, taskChan); err != nil {
			return nil, err
		}
	}
}

func WaitForTaskMonitorObject[T any,
	PT GenericSchemaObjectPointer[T],
](ctx context.Context, c Client, defaultPollRate time.Duration, taskMonitor *TaskMonitorInfo, taskChan chan<- *Task) (*T, http.Header, error) {
	resp, err := WaitForTaskMonitor(ctx, c, defaultPollRate, taskMonitor, taskChan)
	defer DeferredCleanupHTTPResponse(resp)
	if err != nil {
		return nil, nil, err
	}

	headers := resp.Header
	entity, err := DecodeGenericEntity[T, PT](c, resp)
	return entity, headers, err
}
