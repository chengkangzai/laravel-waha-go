package waha

import (
	"net/http"
	"strings"

	"go.laravel.com/httpclient"
)

// Client calls one WAHA host. Its fields group WAHA's endpoints the way
// WAHA's own docs do, so waha.From(ctx).Sessions.List(ctx, nil) lists the
// host's sessions.
//
// Requests go through the application's HTTP client, so
// httpclienttest.New fakes them in your tests.
type Client struct {
	services

	baseURL string
	apiKey  string
	session string
	cfg     Config
}

func newClient(conn Connection, cfg Config) *Client {
	c := &Client{
		baseURL: strings.TrimRight(conn.BaseURL, "/"),
		apiKey:  conn.APIKey,
		session: conn.Session,
		cfg:     cfg,
	}
	c.initServices()
	return c
}

// Session returns a copy of the client that uses another WAHA session for
// every call that takes one:
//
//	waha.From(ctx).Session("sales").Chatting.SendText(ctx, ...)
func (c *Client) Session(name string) *Client {
	copied := *c
	copied.session = name
	copied.initServices()
	return &copied
}

// SessionName returns the WAHA session this client uses.
func (c *Client) SessionName() string {
	return c.session
}

// HTTP returns a request template for WAHA endpoints this SDK doesn't cover
// yet. It carries the base URL, API key, timeouts, and EnsureSuccessful:
//
//	res, err := client.HTTP().Get(ctx, "/api/server/version")
func (c *Client) HTTP() *httpclient.Client {
	return c.request()
}

func (c *Client) request() *httpclient.Client {
	if c.baseURL == "" {
		// Fail with a clear error instead of one about a relative URL. The
		// placeholder host is never contacted: the hook stops the request.
		return httpclient.BaseURL("http://waha.invalid").
			BeforeSending(func(*http.Request) error { return ErrNotConfigured })
	}
	req := httpclient.BaseURL(c.baseURL).
		AcceptJSON().
		Timeout(c.cfg.Timeout).
		ConnectTimeout(c.cfg.ConnectTimeout).
		EnsureSuccessful()
	if c.apiKey != "" {
		req = req.Header("X-Api-Key", c.apiKey)
	}
	return req
}

func decode[T any](res *httpclient.Response, err error) (T, error) {
	var zero T
	if err != nil {
		return zero, err
	}
	if len(res.Body) == 0 {
		return zero, nil
	}
	return res.JSON[T]()
}

// Ptr returns a pointer to v, for optional request fields:
//
//	waha.MessageTextRequest{ChatID: id, Text: "hi", LinkPreview: waha.Ptr(false)}
func Ptr[T any](v T) *T {
	return &v
}
