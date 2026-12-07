// Package waha is a Laravel Go package for WAHA, the self-hosted WhatsApp
// HTTP API (https://waha.devlike.pro).
//
// It gives your application a typed WAHA client with every endpoint from
// WAHA's OpenAPI spec, named connections for several WAHA hosts, and a
// "waha" notification channel that sends notifications as WhatsApp
// messages.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{waha.New()},
//
// Then reach the client from any request, job, or command context:
//
//	_, err := waha.From(r).Chatting.SendText(r, waha.MessageTextRequest{
//		ChatID: "60123456789@c.us",
//		Text:   "Hello from Laravel Go",
//	})
package waha

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	laravel "go.laravel.com"
)

// Config is the package's settings. The default connection is read from the
// environment; add more connections in code with the functions passed to
// [New].
type Config struct {
	// BaseURL is the WAHA server's URL, like https://waha.example.com.
	// WAHA_BASE_URL sets it.
	BaseURL string
	// APIKey is sent as the X-Api-Key header. WAHA_API_KEY sets it.
	APIKey string
	// Session is the WAHA session that requests use unless a call names
	// another one. WAHA_SESSION sets it, and it is "default" unless set.
	Session string
	// Timeout limits each request, including WAHA downloading media for
	// sendImage and friends. WAHA_REQUEST_TIMEOUT sets it in seconds,
	// and it is 60 seconds unless set.
	Timeout time.Duration
	// ConnectTimeout limits connecting to WAHA. WAHA_CONNECT_TIMEOUT sets
	// it in seconds, and it is 10 seconds unless set.
	ConnectTimeout time.Duration
	// Connections are extra WAHA hosts, by name. Reach one with
	// [Waha.Connection]. Fields left empty fall back to the default
	// connection's values (except BaseURL, which each connection needs).
	Connections map[string]Connection
}

// Connection is one WAHA host.
type Connection struct {
	BaseURL string
	APIKey  string
	Session string
}

// Waha is the package and its service. Install it with [New] in
// laravel.Options.Packages, and reach it with [From].
type Waha struct {
	// Client is the default connection, so waha.From(ctx).Chatting works
	// without naming a connection.
	*Client

	configure   []func(cfg *Config)
	cfg         Config
	connections map[string]*Client
}

// New returns the package. Each configure function changes the settings
// that the package read from the environment, for example to add a named
// connection:
//
//	waha.New(func(cfg *waha.Config) {
//		cfg.Connections = map[string]waha.Connection{
//			"marketing": {BaseURL: "https://waha-2.example.com", APIKey: os.Getenv("WAHA_MARKETING_KEY")},
//		}
//	})
func New(configure ...func(cfg *Config)) *Waha {
	return &Waha{configure: configure}
}

// Register installs the package in an application.
func (w *Waha) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		BaseURL:        env.String("WAHA_BASE_URL", ""),
		APIKey:         env.String("WAHA_API_KEY", ""),
		Session:        env.String("WAHA_SESSION", "default"),
		Timeout:        time.Duration(env.Int("WAHA_REQUEST_TIMEOUT", 60)) * time.Second,
		ConnectTimeout: time.Duration(env.Int("WAHA_CONNECT_TIMEOUT", 10)) * time.Second,
	}
	for _, change := range w.configure {
		change(&cfg)
	}
	if err := cfg.validate(); err != nil {
		return err
	}

	w.cfg = cfg
	w.Client = newClient(Connection{BaseURL: cfg.BaseURL, APIKey: cfg.APIKey, Session: cfg.Session}, cfg)
	w.connections = map[string]*Client{}
	for name, conn := range cfg.Connections {
		if conn.APIKey == "" {
			conn.APIKey = cfg.APIKey
		}
		if conn.Session == "" {
			conn.Session = cfg.Session
		}
		w.connections[name] = newClient(conn, cfg)
	}

	app.Services(w)
	app.NotificationChannels(Channel)

	return nil
}

// From returns the Waha that ctx's application installed. It panics if the
// application didn't list waha.New() in its packages.
func From(ctx context.Context) *Waha {
	return laravel.ServicesOf[*Waha](ctx)
}

// Config returns the settings the package started with.
func (w *Waha) Config() Config {
	return w.cfg
}

// Connection returns the client for a named connection from
// [Config.Connections]. An empty name, or "default", returns the default
// connection.
func (w *Waha) Connection(name string) (*Client, error) {
	if name == "" || name == "default" {
		if w.Client == nil {
			return nil, ErrNotConfigured
		}
		return w.Client, nil
	}
	client, ok := w.connections[name]
	if !ok {
		return nil, fmt.Errorf("waha: the connection %q isn't configured", name)
	}
	return client, nil
}

// ErrNotConfigured is returned when a request is sent without WAHA_BASE_URL.
var ErrNotConfigured = errors.New("waha: WAHA_BASE_URL isn't set")

func (cfg Config) validate() error {
	check := func(label, raw string) error {
		if raw == "" {
			return nil
		}
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("waha: %s %q isn't an http(s) URL", label, raw)
		}
		return nil
	}
	if err := check("WAHA_BASE_URL", cfg.BaseURL); err != nil {
		return err
	}
	for name, conn := range cfg.Connections {
		if conn.BaseURL == "" {
			return fmt.Errorf("waha: the connection %q has no BaseURL", name)
		}
		if err := check("the connection "+name+"'s BaseURL", conn.BaseURL); err != nil {
			return err
		}
	}
	if cfg.Timeout <= 0 || cfg.ConnectTimeout <= 0 {
		return errors.New("waha: WAHA_REQUEST_TIMEOUT and WAHA_CONNECT_TIMEOUT must be positive")
	}
	return nil
}
