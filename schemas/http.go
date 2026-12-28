//
// SPDX-License-Identifier: BSD-3-Clause
//

package schemas

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

var (
	ErrIsEmpty    = errors.New("value is empty")
	ErrIsNegative = errors.New("value is negative")

	// ErrNotModified is returned for a conditional GET (If-None-Match) when the
	// service responds with 304 Not Modified, indicating the caller's cached
	// representation is still current. The HTTP response is returned intact
	// alongside this sentinel so callers can read the Etag header for cache
	// bookkeeping. Detect it with errors.Is(err, schemas.ErrNotModified).
	ErrNotModified = errors.New("gofish: resource not modified")
)

// CleanupHTTPResponse MUST be called for any HTTP response to ensure that it is properly closed.
// This function can safely be called even if the HTTP client returned an error.
func CleanupHTTPResponse(response *http.Response) error {
	if response == nil || response.Body == nil {
		return nil
	}

	_, errFlush := io.Copy(io.Discard, response.Body) // EOF doesn't trigger an error
	errClose := response.Body.Close()

	return errors.Join(errFlush, errClose)
}

// DeferredCleanupHTTPResponse is the same as CleanupHTTPResponse but intended to be used when we don't care about the error.
func DeferredCleanupHTTPResponse(response *http.Response) {
	_ = CleanupHTTPResponse(response)
}

// LocationURI returns the Location header in the form that Client methods
// expect. Services may send an absolute URL, but the client adds its endpoint to
// every URI it requests, so only the path and query of such a URL are returned.
// It returns "" if there is no Location header.
func LocationURI(header http.Header) string {
	location := header.Get("Location")
	if u, err := url.Parse(location); err == nil && u.Scheme != "" && u.Opaque == "" {
		return u.RequestURI()
	}
	return location
}

func ParseRetryAfter(retryAfterStr string) (time.Time, error) {
	if retryAfterStr == "" {
		return time.Time{}, ErrIsEmpty
	}

	parsedTime, parseTimeErr := http.ParseTime(retryAfterStr)
	if parseTimeErr == nil {
		return parsedTime, nil
	}

	parsedSeconds, err := strconv.ParseInt(retryAfterStr, 10, 64)
	if err != nil {
		return time.Time{},
			fmt.Errorf("Retry-After value [%s] is neither a time [%w] or duration [%w]",
				retryAfterStr, parseTimeErr, err)
	}

	if parsedSeconds < 0 {
		return time.Time{}, ErrIsNegative
	}

	return time.Now().Add(time.Duration(parsedSeconds) * time.Second), nil
}
