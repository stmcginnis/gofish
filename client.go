//
// SPDX-License-Identifier: BSD-3-Clause
//

package gofish

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httputil"
	"net/textproto"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/stmcginnis/gofish/schemas"
)

const userAgent = "gofish/1.0"
const applicationJSON = "application/json"

// APIClient represents a connection to a Redfish/Swordfish enabled service
// or device.
type APIClient struct {
	// ctx is the context used in the HTTP requests
	ctx context.Context

	// Endpoint is the URL of the *fish service
	endpoint string

	// HTTPClient is for direct http actions
	HTTPClient *http.Client

	// ownedHTTPClient is the HTTP client gofish built for this connection,
	// or nil if the caller supplied one. Logout closes idle connections only
	// on a client gofish owns, because a caller's client may be shared with
	// connections to other services.
	ownedHTTPClient *http.Client

	// Service is the ServiceRoot of this Redfish instance
	Service *Service

	// Auth information saved for later to be able to log out
	auth *schemas.AuthToken

	// authMu guards the session fields of auth. It is a pointer so that the
	// copies made by WithContext keep sharing it, along with auth itself.
	authMu *sync.RWMutex

	// logoutMu serializes Logout across the copies made by WithContext, so
	// the shared session is deleted only once.
	logoutMu *sync.Mutex

	// sem used to limit number of concurrent requests
	sem chan bool

	// dumpWriter will receive HTTP dumps if non-nil.
	dumpWriter io.Writer

	// dumpMu guards the dumpWriter field. It is only held to read, replace
	// or copy the field, never while writing a dump. It is a pointer, shared
	// by the copies made by WithContext and CloneWithSession.
	dumpMu *sync.Mutex

	// dumpWriteMu serializes writes to the dump writer, across the same
	// copies as dumpMu. It is separate from dumpMu so that a writer that
	// blocks does not hold up clients that have no dump writer.
	dumpWriteMu *sync.Mutex

	// keepAlive is a flag to indicate if we should try to keep idle connections open
	keepAlive bool

	Settings schemas.ClientSettings
}

// Session holds the session ID and auth token needed to identify an
// authenticated client
type Session struct {
	ID    string
	Token string
}

// ClientConfig holds the settings for establishing a connection.
type ClientConfig struct {
	// Endpoint is the URL of the redfish service
	Endpoint string

	// Username is the optional user name to authenticate with.
	Username string

	// Password is the password to use for authentication.
	Password string

	// Session is an optional session ID+token obtained from a previous session
	// If this is set, it is preferred over Username and Password
	Session *Session

	// Insecure controls whether to enforce SSL certificate validity.
	Insecure bool

	// TLSHandshakeTimeout is the TLS handshake timeout in seconds.
	// When zero or negative, http.DefaultTransport's default (10s) is used.
	// To disable the timeout, pass a custom HTTPClient.
	TLSHandshakeTimeout int

	// HTTPClient is the optional client to connect with. Logout does not
	// close its idle connections, so it can be shared with clients for other
	// services; close them yourself when you no longer need the client.
	HTTPClient *http.Client

	// DumpWriter is an optional io.Writer to receive dumps of HTTP
	// requests and responses. See SetDumpWriter for how it is used.
	DumpWriter io.Writer

	// BasicAuth tells the APIClient if basic auth should be used (true) or token based auth must be used (false)
	BasicAuth bool

	// The maximum number of concurrent HTTP requests that will be made (default: 1)
	MaxConcurrentRequests int64

	// ReuseConnections can be useful if executing a lot of requests. Setting to `true` allows
	// the TCP sessions to remain open and reused betweeen subsequent calls.
	ReuseConnections bool

	// NoModifyTransport if set indicates that the API client won't attempt to make any changes to the transport
	NoModifyTransport bool

	// AutoExpand enables $expand if supported and automatically falls back if $expand fails.
	AutoExpand bool

	// AutoExpandLevels sets how many levels deep $expand should inline
	// resources, when the BMC's ServiceRoot says it supports $levels. The
	// value is clamped to the MaxLevels the service advertises. Has no effect
	// unless AutoExpand is also true. At 0 no $levels is sent and the service
	// picks its own depth.
	//
	// Each inlined resource is retained as raw JSON on its parent until the
	// matching getter consumes it, so a deep expand holds roughly the size of
	// the expanded response in memory.
	AutoExpandLevels uint
}

// setupClientWithConfig setups the client using the client config
func setupClientWithConfig(ctx context.Context, config *ClientConfig) (c *APIClient, err error) {
	if !strings.HasPrefix(config.Endpoint, "http") {
		return c, fmt.Errorf("endpoint must starts with http or https")
	}

	client := &APIClient{
		endpoint:    config.Endpoint,
		dumpWriter:  config.DumpWriter,
		ctx:         ctx,
		authMu:      new(sync.RWMutex),
		logoutMu:    new(sync.Mutex),
		dumpMu:      new(sync.Mutex),
		dumpWriteMu: new(sync.Mutex),
	}

	client.sem = make(chan bool, max(1, config.MaxConcurrentRequests))

	if config.HTTPClient == nil {
		defaultTransport := http.DefaultTransport.(*http.Transport)
		tlsHandshakeTimeout := defaultTransport.TLSHandshakeTimeout
		if config.TLSHandshakeTimeout > 0 {
			tlsHandshakeTimeout = time.Duration(config.TLSHandshakeTimeout) * time.Second
		}
		transport := &http.Transport{
			Proxy:                 defaultTransport.Proxy,
			DialContext:           defaultTransport.DialContext,
			MaxIdleConns:          defaultTransport.MaxIdleConns,
			IdleConnTimeout:       defaultTransport.IdleConnTimeout,
			ExpectContinueTimeout: defaultTransport.ExpectContinueTimeout,
			// Clone rather than share the pointer. The default transport's config
			// belongs to the whole process, and both the InsecureSkipVerify write
			// below and net/http's HTTP/2 setup write into whatever config a
			// transport holds.
			TLSClientConfig:     defaultTransport.TLSClientConfig.Clone(),
			TLSHandshakeTimeout: tlsHandshakeTimeout,
			// Without this, Go disables HTTP/2 negotiation whenever TLSClientConfig
			// is non-nil. Setting it to true re-enables ALPN-based negotiation so
			// the protocol is selected during the TLS handshake as usual.
			ForceAttemptHTTP2: true,
		}

		config.HTTPClient = &http.Client{Transport: transport}
		client.ownedHTTPClient = config.HTTPClient
	}

	client.HTTPClient = config.HTTPClient

	// if the provided HTTPClient uses a standard Transport, we want to
	// amend its configuration to match what was provided to us if the user allows it.
	// otherwise we'll rely on the user to configure the transport as they claim it's configured.
	if transport, ok := client.HTTPClient.Transport.(*http.Transport); ok && !config.NoModifyTransport {
		if config.Insecure {
			// If we're using the default transport, need to make sure there
			// is a TLSClientConfig set in order to set the SkipVerify flag.
			if transport.TLSClientConfig == nil {
				transport.TLSClientConfig = &tls.Config{
					MinVersion: tls.VersionTLS12,
				}
			}
			transport.TLSClientConfig.InsecureSkipVerify = true
		}

		// Without this, Go disables HTTP/2 negotiation whenever TLSClientConfig
		// is non-nil. Setting it to true re-enables ALPN-based negotiation so
		// the protocol is selected during the TLS handshake as usual.
		transport.ForceAttemptHTTP2 = true

		if config.ReuseConnections {
			transport.DisableKeepAlives = false
			transport.IdleConnTimeout = 1 * time.Minute
		}

		if config.TLSHandshakeTimeout > 0 {
			transport.TLSHandshakeTimeout = time.Duration(config.TLSHandshakeTimeout) * time.Second
		}
	}

	// Allow provided HTTPClients that don't use the standard Transport to reuse connections.
	if config.ReuseConnections {
		client.keepAlive = true
	}

	// Fetch the service root
	client.Service, err = ServiceRoot(client)
	if err != nil {
		return nil, err
	}

	// Init default settings
	if config.AutoExpand && client.Service != nil {
		expand := schemas.ExpandNone
		protocolFeats := client.Service.ProtocolFeaturesSupported
		if protocolFeats.ExpandQuery.NoLinks {
			expand = schemas.ExpandOptionPeriod
		} else if protocolFeats.ExpandQuery.Links {
			expand = schemas.ExpandOptionTilde
		} else if protocolFeats.ExpandQuery.ExpandAll {
			expand = schemas.ExpandOptionAsterisk
		}

		if expand != schemas.ExpandNone {
			queryOpts := []schemas.QueryOption{schemas.WithExpand(expand), schemas.WithExpandFallback(true)}

			if levels := config.AutoExpandLevels; levels > 0 && protocolFeats.ExpandQuery.Levels {
				if maxLevels := protocolFeats.ExpandQuery.MaxLevels; maxLevels > 0 && levels > maxLevels {
					levels = maxLevels
				}

				// The spec requires MaxLevels whenever Levels is true, so a
				// service that omits it leaves levels unclamped above. Bound
				// the conversion: a value that wraps negative is silently
				// dropped by BuildQuery instead of being sent.
				queryOpts = append(queryOpts, schemas.WithExpandLevel(int(min(levels, math.MaxInt32))))
			}

			client.Settings.DefaultQueryOptions = append(client.Settings.DefaultQueryOptions,
				schemas.WithCollectionQueryOpts(queryOpts...))
		}
	}

	return client, nil
}

// setupClientWithEndpoint setups the client using only the endpoint
func setupClientWithEndpoint(ctx context.Context, endpoint string) (c *APIClient, err error) {
	if !strings.HasPrefix(endpoint, "http") {
		return c, fmt.Errorf("endpoint must starts with http or https")
	}

	client := &APIClient{
		endpoint:    endpoint,
		ctx:         ctx,
		sem:         make(chan bool, 1),
		authMu:      new(sync.RWMutex),
		logoutMu:    new(sync.Mutex),
		dumpMu:      new(sync.Mutex),
		dumpWriteMu: new(sync.Mutex),
	}
	// This client uses http.DefaultTransport, which the whole process
	// shares, so it is not recorded as owned and Logout leaves its pool
	// alone.
	client.HTTPClient = &http.Client{}

	// Fetch the service root
	client.Service, err = ServiceRoot(client)
	if err != nil {
		return nil, err
	}

	return client, nil
}

// setupClientAuth setups the authentication in the client using the client config
func (c *APIClient) setupClientAuth(config *ClientConfig) error {
	if config.Session != nil {
		c.auth = &schemas.AuthToken{
			Session: config.Session.ID,
			Token:   config.Session.Token,
		}
	} else if config.Username != "" {
		var auth *schemas.AuthToken
		if config.BasicAuth {
			auth = &schemas.AuthToken{
				Username:  config.Username,
				Password:  config.Password,
				BasicAuth: true,
			}
		} else {
			var err error
			auth, err = c.Service.CreateSession(config.Username, config.Password)
			if err != nil {
				return err
			}
		}

		c.auth = auth
	}

	return nil
}

// Connect creates a new client connection to a Redfish service.
func Connect(config ClientConfig) (c *APIClient, err error) { //nolint:gocritic
	return ConnectContext(context.Background(), config)
}

// ConnectContext is the same as Connect, but sets the ctx.
func ConnectContext(ctx context.Context, config ClientConfig) (c *APIClient, err error) { //nolint:gocritic
	client, err := setupClientWithConfig(ctx, &config)
	if err != nil {
		return c, err
	}

	// Authenticate with the service
	err = client.setupClientAuth(&config)
	if err != nil {
		return c, err
	}

	return client, err
}

// ConnectDefault creates an unauthenticated connection to a Redfish service.
func ConnectDefault(endpoint string) (c *APIClient, err error) {
	return ConnectDefaultContext(context.Background(), endpoint)
}

// ConnectDefaultContext is the same as ConnectDefault, but sets the ctx.
func ConnectDefaultContext(ctx context.Context, endpoint string) (c *APIClient, err error) {
	client, err := setupClientWithEndpoint(ctx, endpoint)
	if err != nil {
		return c, err
	}

	return client, err
}

// GetService returns the APIClient's service.
func (c *APIClient) GetService() *Service {
	return c.Service
}

// WithContext returns a copy of the client using the provided context
func (c *APIClient) WithContext(ctx context.Context) *APIClient {
	c.lockDump()
	newClient := *c
	c.unlockDump()
	newClient.ctx = ctx

	// clone the service onto the new client so that any requests against it use the proper client
	newService := Service{}
	if newClient.Service != nil {
		newService = *newClient.Service
	}

	newClient.Service = &newService
	newClient.Service.SetClient(&newClient)

	return &newClient
}

// CloneWithSession will create a new Client with a session instead of basic auth.
func (c *APIClient) CloneWithSession() (*APIClient, error) {
	origAuth, ok := c.authSnapshot()
	if !ok {
		return nil, fmt.Errorf("client has no credentials to create a session")
	}
	if origAuth.Session != "" {
		return nil, fmt.Errorf("client already has a session")
	}
	if origAuth.Username == "" {
		return nil, fmt.Errorf("client has no credentials to create a session")
	}

	c.lockDump()
	newClient := *c
	c.unlockDump()
	newClient.HTTPClient = c.HTTPClient
	// The clone shares c's HTTP client, so leave closing its pool to c.
	newClient.ownedHTTPClient = nil
	service, err := ServiceRoot(&newClient)
	if err != nil {
		return nil, err
	}
	newClient.Service = service

	auth, err := newClient.Service.CreateSession(
		origAuth.Username,
		origAuth.Password)
	if err != nil {
		return nil, err
	}
	newClient.auth = auth
	newClient.authMu = new(sync.RWMutex)
	newClient.logoutMu = new(sync.Mutex)

	return &newClient, err
}

// GetSession retrieves the session data from an initialized APIClient. An error
// is returned if the client is not authenticated.
func (c *APIClient) GetSession() (*Session, error) {
	auth, ok := c.authSnapshot()
	if !ok || auth.Session == "" {
		return nil, fmt.Errorf("client not authenticated")
	}
	return &Session{
		ID:    auth.Session,
		Token: auth.Token,
	}, nil
}

// authSnapshot returns a copy of the client's auth information, and false if
// the client has none. Logout may clear the session while requests are in
// flight, so readers work from a copy rather than from c.auth. A nil authMu
// is tolerated so a hand-built APIClient does not panic; it provides no
// synchronization.
func (c *APIClient) authSnapshot() (schemas.AuthToken, bool) {
	if c.auth == nil {
		return schemas.AuthToken{}, false
	}
	if c.authMu != nil {
		c.authMu.RLock()
		defer c.authMu.RUnlock()
	}
	return *c.auth, true
}

// Get performs a HEAD request against the Redfish service.
func (c *APIClient) Head(url string) (*http.Response, error) {
	return c.HeadWithHeaders(url, nil)
}

// GetWithHeaders performs a HEAD request against the Redfish service but allowing custom headers
func (c *APIClient) HeadWithHeaders(url string, customHeaders map[string]string) (*http.Response, error) {
	relativePath := url
	if relativePath == "" {
		relativePath = schemas.DefaultServiceRoot
	}

	return c.runRequestWithHeaders(http.MethodHead, relativePath, nil, customHeaders)
}

// Get performs a GET request against the Redfish service.
func (c *APIClient) Get(url string) (*http.Response, error) {
	return c.GetWithHeaders(url, nil)
}

// GetWithContext performs a GET request against the Redfish service that also
// ends when ctx is done. This includes the wait for other requests to finish and
// reading the response body. The client's own context applies as well. The
// caller must close the response body.
func (c *APIClient) GetWithContext(ctx context.Context, url string) (*http.Response, error) {
	// context.AfterFunc runs cancel in a goroutine, so without this check the
	// request could still be sent.
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	parent := c.ctx
	if parent == nil {
		parent = context.Background()
	}
	reqCtx, cancel := context.WithCancel(parent)
	stop := context.AfterFunc(ctx, cancel)
	release := func() {
		stop()
		cancel()
	}

	resp, err := c.WithContext(reqCtx).Get(url)
	if err != nil {
		release()
		if ctx.Err() != nil {
			schemas.DeferredCleanupHTTPResponse(resp)
			return nil, ctx.Err()
		}
		return resp, err
	}
	resp.Body = &contextBody{ReadCloser: resp.Body, clientCtx: parent, release: release}
	return resp, nil
}

// contextBody is the body of a response to GetWithContext. It releases the
// request's context when it is closed.
type contextBody struct {
	io.ReadCloser
	clientCtx context.Context
	release   func()
}

func (b *contextBody) Close() error {
	defer b.release()
	return b.ReadCloser.Close()
}

// ClientContext returns the client's own context. schemas.WaitForTaskMonitor
// uses it to stop waiting between two requests when that context is done.
func (b *contextBody) ClientContext() context.Context { return b.clientCtx }

// GetWithHeaders performs a GET request against the Redfish service but allowing custom headers
func (c *APIClient) GetWithHeaders(url string, customHeaders map[string]string) (*http.Response, error) {
	relativePath := url
	if relativePath == "" {
		relativePath = schemas.DefaultServiceRoot
	}

	return c.runRequestWithHeaders(http.MethodGet, relativePath, nil, customHeaders)
}

// Post performs a Post request against the Redfish service.
func (c *APIClient) Post(url string, payload any) (*http.Response, error) {
	return c.PostWithHeaders(url, payload, nil)
}

// PostWithHeaders performs a Post request against the Redfish service but allowing custom headers
func (c *APIClient) PostWithHeaders(url string, payload any, customHeaders map[string]string) (*http.Response, error) {
	return c.runRequestWithHeaders(http.MethodPost, url, payload, customHeaders)
}

// PostMultipart performs a Post request against the Redfish service with multipart payload.
func (c *APIClient) PostMultipart(url string, payload map[string]io.Reader) (*http.Response, error) {
	return c.PostMultipartWithHeaders(url, payload, nil)
}

// PostMultipartWithHeadersperforms a Post request against the Redfish service with multipart payload but allowing custom headers
func (c *APIClient) PostMultipartWithHeaders(url string, payload map[string]io.Reader, customHeaders map[string]string) (*http.Response, error) {
	return c.runRequestWithMultipartPayloadWithHeaders(http.MethodPost, url, payload, customHeaders)
}

// Put performs a Put request against the Redfish service.
func (c *APIClient) Put(url string, payload any) (*http.Response, error) {
	return c.PutWithHeaders(url, payload, nil)
}

// PutWithHeaders performs a Put request against the Redfish service but allowing custom headers
func (c *APIClient) PutWithHeaders(url string, payload any, customHeaders map[string]string) (*http.Response, error) {
	return c.runRequestWithHeaders(http.MethodPut, url, payload, customHeaders)
}

// Patch performs a Patch request against the Redfish service.
func (c *APIClient) Patch(url string, payload any) (*http.Response, error) {
	return c.PatchWithHeaders(url, payload, nil)
}

// PatchWithHeaders performs a Patch request against the Redfish service but allowing custom headers
func (c *APIClient) PatchWithHeaders(url string, payload any, customHeaders map[string]string) (*http.Response, error) {
	return c.runRequestWithHeaders(http.MethodPatch, url, payload, customHeaders)
}

// Delete performs a Delete request against the Redfish service
func (c *APIClient) Delete(url string) (*http.Response, error) {
	return c.DeleteWithHeaders(url, nil)
}

// DeleteWithHeaders performs a Delete request against the Redfish service but allowing custom headers
func (c *APIClient) DeleteWithHeaders(url string, customHeaders map[string]string) (*http.Response, error) {
	resp, err := c.runRequestWithHeaders(http.MethodDelete, url, nil, customHeaders)
	defer schemas.DeferredCleanupHTTPResponse(resp)
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// runRequestWithHeaders performs JSON REST calls but allowing custom headers
func (c *APIClient) runRequestWithHeaders(method, url string, payload any, customHeaders map[string]string) (*http.Response, error) {
	if url == "" {
		return nil, fmt.Errorf("unable to execute request, no target provided")
	}

	var payloadBuffer io.ReadSeeker
	if payload != nil {
		body, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		payloadBuffer = bytes.NewReader(body)
	}

	return c.runRawRequestWithHeaders(method, url, payloadBuffer, applicationJSON, customHeaders)
}

// runRequestWithMultipartPayloadWithHeaders performs REST calls with a multipart payload but allowing custom headers
func (c *APIClient) runRequestWithMultipartPayloadWithHeaders(method, url string, payload map[string]io.Reader, customHeaders map[string]string) (*http.Response, error) {
	if url == "" {
		return nil, fmt.Errorf("unable to execute request, no target provided")
	}

	var payloadBuffer bytes.Buffer
	var err error
	payloadWriter := multipart.NewWriter(&payloadBuffer)
	for key, reader := range payload {
		var partWriter io.Writer
		if file, ok := reader.(*os.File); ok {
			// Add a file stream
			if partWriter, err = payloadWriter.CreateFormFile(key, filepath.Base(file.Name())); err != nil {
				return nil, err
			}
		} else {
			// Add other fields
			if partWriter, err = createFormField(key, payloadWriter); err != nil {
				return nil, err
			}
		}
		if _, err = io.Copy(partWriter, reader); err != nil {
			return nil, err
		}
	}
	payloadWriter.Close()

	return c.runRawRequestWithHeaders(method, url, bytes.NewReader(payloadBuffer.Bytes()), payloadWriter.FormDataContentType(), customHeaders)
}

var quoteEscaper = strings.NewReplacer("\\", "\\\\", `"`, "\\\"")

func escapeQuotes(s string) string {
	return quoteEscaper.Replace(s)
}

// createFormField create form field with Content-Type
func createFormField(fieldname string, w *multipart.Writer) (io.Writer, error) {
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition",
		fmt.Sprintf(`form-data; name=%q`, escapeQuotes(fieldname)))
	h.Set("Content-Type", "application/json")
	return w.CreatePart(h)
}

// runRawRequest actually performs the REST calls
func (c *APIClient) runRawRequest(method, url string, payloadBuffer io.ReadSeeker, contentType string) (*http.Response, error) {
	return c.runRawRequestWithHeaders(method, url, payloadBuffer, contentType, nil)
}

// RunRawRequestWithHeaders actually performs the REST calls but allowing custom headers
func (c *APIClient) RunRawRequestWithHeaders(method, url string, payloadBuffer io.ReadSeeker, contentType string, customHeaders map[string]string) (*http.Response, error) {
	return c.runRawRequestWithHeaders(method, url, payloadBuffer, contentType, customHeaders)
}

// acquireSemaphore blocks until either the http concurrency semaphore is acquired or the context is cancelled
func (c *APIClient) acquireSemaphore() error {
	select {
	case <-c.ctx.Done():
		return c.ctx.Err()
	case c.sem <- true:
		return nil
	}
}

// releaseSemaphore releases the http concurrency semaphore
func (c *APIClient) releaseSemaphore() {
	<-c.sem
}

// runRawRequestWithHeaders actually performs the REST calls but allowing custom headers
func (c *APIClient) runRawRequestWithHeaders(method, url string, payloadBuffer io.ReadSeeker, contentType string, customHeaders map[string]string) (*http.Response, error) {
	if url == "" {
		return nil, schemas.ConstructError(0, []byte("unable to execute request, no target provided"))
	}

	endpoint := fmt.Sprintf("%s%s", c.endpoint, url)
	req, err := http.NewRequestWithContext(c.ctx, method, endpoint, payloadBuffer)
	if err != nil {
		return nil, err
	}

	// Add common headers
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", applicationJSON)

	// Add custom headers
	for k, v := range customHeaders {
		if k == "" && v == "" { // Quick check to avoid empty headers
			continue
		}

		// Set Content-Length custom headers on the request
		// since its ignored when set using Header.Set()
		if strings.EqualFold("Content-Length", k) {
			req.ContentLength, err = strconv.ParseInt(v, 10, 64) // base 10, 64 bit
			if err != nil {
				return nil, schemas.ConstructError(0, []byte("error parsing custom Content-Length header"))
			}

			continue
		}

		req.Header.Set(k, v)
	}

	// Add content info if present
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	// Add auth info if authenticated
	if auth, ok := c.authSnapshot(); ok {
		if auth.Token != "" {
			req.Header.Set("X-Auth-Token", auth.Token)
		} else if auth.BasicAuth && auth.Username != "" && auth.Password != "" {
			encodedAuth := base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%v:%v", auth.Username, auth.Password)))
			req.Header.Set("Authorization", fmt.Sprintf("Basic %v", encodedAuth))
		}
	}

	req.Close = true
	if c.keepAlive {
		req.Close = false
		req.Header.Add("Connection", "keep-alive")
	}

	// Dump request if needed.
	if c.currentDumpWriter() != nil {
		if err := c.dumpRequest(req); err != nil {
			return nil, err
		}
	}

	if err := c.acquireSemaphore(); err != nil {
		return nil, err
	}
	resp, droppedTo, err := c.do(req)
	c.releaseSemaphore()
	if err != nil {
		return nil, err
	}

	// Dump response if needed.
	if c.currentDumpWriter() != nil {
		if err := c.dumpResponse(resp); err != nil {
			defer schemas.DeferredCleanupHTTPResponse(resp)
			return nil, err
		}
	}

	if droppedTo != "" {
		return nil, droppedWriteError(resp, method, droppedTo)
	}

	// A 304 Not Modified is the successful outcome of a conditional GET: the
	// caller sent If-None-Match and their cached representation is still valid.
	// Return the response intact (so the caller can read the Etag header) along
	// with a sentinel so it can be told apart from a real error. Backward
	// compatible: callers that don't send If-None-Match never receive a 304.
	if resp.StatusCode == http.StatusNotModified {
		return resp, schemas.ErrNotModified
	}

	if resp.StatusCode != 200 && resp.StatusCode != 201 && resp.StatusCode != 202 && resp.StatusCode != 204 {
		defer schemas.DeferredCleanupHTTPResponse(resp)
		payload, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, schemas.ConstructError(0, []byte(err.Error()))
		}
		return nil, schemas.ConstructError(resp.StatusCode, payload)
	}

	return resp, err
}

// do sends a request, but does not follow a redirect that drops a write.
//
// net/http follows a 301 or 302 to a write, such as a PATCH, with a GET. That
// GET succeeds, which would hide that the write was not repeated. In that case
// do returns the redirect itself, and droppedTo is the scheme and host it points
// to. The rest of that URL is left out, as it may hold credentials. Other
// redirects are followed: a 307 or 308 keeps the method, and a service sends a
// 303 after it has processed the write, to point at the result.
func (c *APIClient) do(req *http.Request) (resp *http.Response, droppedTo string, err error) {
	// Work on a copy, as the client may belong to the caller.
	client := *c.HTTPClient
	checkRedirect := client.CheckRedirect
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		// Read these first, as the caller's CheckRedirect may replace *next.
		code := next.Response.StatusCode
		target := next.URL.Scheme + "://" + next.URL.Host
		method := via[len(via)-1].Method

		if checkRedirect != nil {
			if err := checkRedirect(next, via); err != nil {
				return err
			}
		} else if len(via) >= 10 { // the default policy of net/http
			return errors.New("stopped after 10 redirects")
		}

		// The method of next is read after the caller's CheckRedirect, which may
		// have restored the original one.
		isWrite := method != http.MethodGet && method != http.MethodHead
		if (code == http.StatusMovedPermanently || code == http.StatusFound) && isWrite && next.Method == http.MethodGet {
			droppedTo = target
			return http.ErrUseLastResponse
		}
		return nil
	}

	resp, err = client.Do(req)
	return resp, droppedTo, err
}

// droppedWriteError closes resp, a redirect that do did not follow, and returns
// the error for the write. It does not read the body, as the service may be slow
// to send it.
func droppedWriteError(resp *http.Response, method, droppedTo string) error {
	_ = resp.Body.Close()
	return schemas.ConstructError(resp.StatusCode, []byte(fmt.Sprintf(
		"%s was redirected to %s and not repeated there, use that address as the endpoint", method, droppedTo)))
}

// errRequestDump is returned, wrapped with the writer's error, for a request
// that was not sent because its dump could not be written.
var errRequestDump = errors.New("unable to write request dump")

// dumpRequest writes outgoing client requests to dumpWriter
func (c *APIClient) dumpRequest(req *http.Request) error {
	d, err := httputil.DumpRequestOut(req, true)
	if err != nil {
		return schemas.ConstructError(0, []byte(err.Error()))
	}

	if err := c.writeDump(d); err != nil {
		return fmt.Errorf("%w: %w", errRequestDump, err)
	}
	return nil
}

// dumpResponse writes incoming responses to dumpWriter. A failure to write
// the dump is ignored: the service has already processed the request, so an
// error would hide its result and could make the caller send it again.
func (c *APIClient) dumpResponse(resp *http.Response) error {
	d, err := httputil.DumpResponse(resp, true)
	if err != nil {
		return schemas.ConstructError(0, []byte(err.Error()))
	}

	_ = c.writeDump(d)
	return nil
}

// lockDump and unlockDump guard the dump writer. A nil dumpMu is tolerated
// so a hand-built APIClient does not panic.
func (c *APIClient) lockDump() {
	if c.dumpMu != nil {
		c.dumpMu.Lock()
	}
}

func (c *APIClient) unlockDump() {
	if c.dumpMu != nil {
		c.dumpMu.Unlock()
	}
}

// currentDumpWriter returns the dump writer, or nil if none is set.
func (c *APIClient) currentDumpWriter() io.Writer {
	c.lockDump()
	defer c.unlockDump()
	return c.dumpWriter
}

// writeDump writes one dump to the dump writer. Writes are serialized for the
// client and its copies, so dumps from concurrent requests are not mixed.
func (c *APIClient) writeDump(d []byte) error {
	if c.dumpWriteMu != nil {
		c.dumpWriteMu.Lock()
		defer c.dumpWriteMu.Unlock()
	}

	// Look up the writer after the wait, as it may have been replaced or
	// removed in the meantime.
	w := c.currentDumpWriter()
	if w == nil {
		return nil
	}
	_, err := w.Write(append(d, '\n'))
	return err
}

// logoutTimeout is how long one Logout DELETE attempt will wait, including
// time spent queued behind other requests for the request semaphore. Tests
// may change this value and must not use t.Parallel.
var logoutTimeout = 30 * time.Second

// Logout deletes any active session. Useful to defer logout when creating
// a new connection.
//
// Logout ignores cancellation and the deadline of the client's context so a
// short or cancelled context does not abort the DELETE. Each DELETE attempt
// is bounded by logoutTimeout, including time spent waiting for the request
// semaphore. The semaphore is shared by this client, its WithContext copies,
// and clients created by CloneWithSession. MaxConcurrentRequests defaults to
// 1, so a long GET or firmware upload holding the slot can cause the attempt
// to time out.
//
// Concurrent Logout calls on WithContext copies are serialized. If the
// service does not respond, each call uses a full logoutTimeout and the
// waits add up. Once a DELETE succeeds, later calls see no session and
// return immediately. A DELETE answered with 404 means the session is
// already gone, so the token is cleared as well. On timeout or any other
// failed DELETE the token is kept, so Logout can be retried.
//
// Logout then closes the idle connections of the HTTP client if gofish built
// it. A client passed in ClientConfig.HTTPClient is left alone, because it
// may be shared with clients for other services.
func (c *APIClient) Logout() {
	if c == nil || c.Service == nil || c.auth == nil {
		return
	}
	if c.logoutMu != nil {
		c.logoutMu.Lock()
		defer c.logoutMu.Unlock()
	}

	// Only a session-based login has a session URL to delete. BasicAuth
	// and a token reused with an empty session ID have nothing to tear
	// down on the service; DeleteSession("") would only fail locally.
	if auth, _ := c.authSnapshot(); auth.Session != "" {
		// The client context may be cancelled (f.e. downstream request is
		// aborted) before or during Logout, so delete the session with a
		// bounded context of its own. Use a copy of the client for that,
		// because other goroutines may be reading c.ctx.
		parent := c.ctx
		if parent == nil {
			parent = context.Background()
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), logoutTimeout)
		defer cancel()

		// A 404 means the service no longer has the session, so the token
		// is cleared as well. Any other error keeps it for a retry.
		var rfErr *schemas.Error
		client := c.WithContext(ctx)
		err := client.Service.DeleteSession(auth.Session)
		if errors.Is(err, errRequestDump) {
			// The DELETE was not sent. A broken dump writer, such as a file
			// closed before a deferred Logout, must not leave the session
			// open, so send it without a dump.
			client.SetDumpWriter(nil)
			err = client.Service.DeleteSession(auth.Session)
		}
		if err == nil || (errors.As(err, &rfErr) && rfErr.HTTPReturnedStatusCode == http.StatusNotFound) {
			c.clearSession()
		}
	}

	// Closing a caller-supplied client's pool would also drop the
	// keep-alive connections of every other service that shares it.
	if c.ownedHTTPClient != nil && c.HTTPClient == c.ownedHTTPClient {
		c.HTTPClient.CloseIdleConnections()
	}
}

// clearSession cleans up the invalid session token and ID after a successful
// Logout. A nil authMu is tolerated so a hand-built APIClient does not
// panic; it provides no synchronization.
func (c *APIClient) clearSession() {
	if c.authMu != nil {
		c.authMu.Lock()
		defer c.authMu.Unlock()
	}
	c.auth.Session = ""
	c.auth.Token = ""
}

// SetDumpWriter sets the client the DumpWriter dynamically.
//
// Each request is dumped before it is sent. If that dump cannot be written,
// the request is not sent and the writer's error is returned; only Logout
// goes ahead without the dump. A response dump that cannot be written is
// ignored, because the service has already processed the request.
//
// Dumps from the client and its WithContext and CloneWithSession copies are
// written one at a time, so a slow writer holds up all requests that are
// dumped, including the DELETE sent by Logout. A writer must not send
// requests through a client that dumps to it. SetDumpWriter does not wait
// for a dump that is being written, so the previous writer may still be in
// use when it returns.
func (c *APIClient) SetDumpWriter(writer io.Writer) {
	c.lockDump()
	defer c.unlockDump()
	c.dumpWriter = writer
}

func (c *APIClient) GetSettings() schemas.ClientSettings {
	return c.Settings
}

// Deref is a convenience wrapper to get optional values from schema objects.
//
// Pointer values in objects are optional values, so if you want to see if the
// service reported a value, then you need to explicitly check for nil:
//
//	// Did we get a display order?
//	if attribuate.DisplayOrder {
//			// Nothing reported
//	}
//
// But if we don't care if it was reported by the service and we just want its
// value, being fine with its zero-value if it wasn't provided, we can do:
//
//	var value int
//	value = Deref(attribute.DisplayOrder)
func Deref[T any](v *T) T {
	var result T
	if v == nil {
		return result
	}
	return *v
}

// ToRef is a convenience wrapper to get a pointer to a value. This is useful
// when assigning a value to an optional API object field that expects a pointer.
func ToRef[T any](v T) *T {
	return &v
}
