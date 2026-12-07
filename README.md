# WAHA for Laravel Go

[![Tests](https://github.com/chengkangzai/laravel-waha-go/actions/workflows/tests.yml/badge.svg)](https://github.com/chengkangzai/laravel-waha-go/actions/workflows/tests.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/chengkangzai/laravel-waha-go.svg)](https://pkg.go.dev/github.com/chengkangzai/laravel-waha-go)

A [Laravel Go](https://laravel.com/go) package for [WAHA](https://waha.devlike.pro), the self-hosted WhatsApp HTTP API.

- A typed client for every WAHA endpoint (184 operations, generated from WAHA's OpenAPI spec)
- A `waha` notification channel, so notifications can go out as WhatsApp messages
- Named connections for several WAHA hosts
- Requests go through Laravel's HTTP client, so `httpclienttest` fakes them in your tests

Also available for [Laravel PHP](https://github.com/chengkangzai/laravel-waha-saloon-sdk) and [Laravel Rust](https://github.com/chengkangzai/laravel-waha-rs).

> [!WARNING]
> Laravel Go is in beta (0.x), and so is this package. Expect breaking changes before 1.0.

## Installation

```shell
go get github.com/chengkangzai/laravel-waha-go
```

List the package in `bootstrap/app.go`:

```go
import waha "github.com/chengkangzai/laravel-waha-go"

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{waha.New()},
		// ...
	}
}
```

## Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `WAHA_BASE_URL` | | Your WAHA server, like `https://waha.example.com` |
| `WAHA_API_KEY` | | Sent as the `X-Api-Key` header |
| `WAHA_SESSION` | `default` | The session used when a call doesn't name one |
| `WAHA_REQUEST_TIMEOUT` | `60` | Seconds per request. Keep it generous for media sends |
| `WAHA_CONNECT_TIMEOUT` | `10` | Seconds to connect |

If `WAHA_BASE_URL` isn't an http(s) URL, the application won't start.

### Several WAHA hosts

Add named connections in code. Empty `APIKey` and `Session` fields fall back to the default connection's values:

```go
waha.New(func(cfg *waha.Config) {
	cfg.Connections = map[string]waha.Connection{
		"marketing": {BaseURL: "https://waha-2.example.com", APIKey: os.Getenv("WAHA_MARKETING_KEY")},
	}
})
```

## Usage

Get the client from any request, job or command context with `waha.From`. Its fields follow the groups in WAHA's docs: `Sessions`, `Chatting`, `Chats`, `Contacts`, `Groups`, `Channels`, `Labels`, `Status`, `Presence` and so on.

```go
func Notify(r *web.Request) *web.Response {
	msg, err := waha.From(r).Chatting.SendText(r, waha.MessageTextRequest{
		ChatID: waha.ChatID("+60 12-345 6789"), // "60123456789@c.us"
		Text:   "Your table is ready!",
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(msg)
}
```

The client fills in the `session` path parameter, query parameter or body field for you. To use another session or host:

```go
client := waha.From(ctx).Session("sales")              // another session
marketing, err := waha.From(ctx).Connection("marketing") // another host
```

Optional request fields are pointers. `waha.Ptr` builds one:

```go
chats, err := waha.From(ctx).Chats.GetChatsOverview(ctx, &waha.ChatsGetChatsOverviewParams{
	Limit: waha.Ptr[int64](20),
})
```

Every non-2xx response comes back as a `*httpclient.StatusError`:

```go
var status *httpclient.StatusError
if errors.As(err, &status) && status.Response.Status == http.StatusNotFound {
	// The session doesn't exist...
}
```

To call an endpoint the generated client doesn't cover yet, `HTTP()` gives you a request that already has the base URL, API key and timeouts:

```go
res, err := waha.From(ctx).HTTP().Get(ctx, "/api/server/version")
```

## Notifications

Have your notifiable implement `waha.Notifiable`. Returning `""` skips WhatsApp for that user:

```go
func (u User) WahaChatID() string {
	return waha.ChatID(u.Phone)
}
```

Then add a `waha.Message` to the notification's `Channels`:

```go
func (n OrderShipped) Messages(user *models.User) (notification.Messages, error) {
	return notification.Messages{
		Mail: mails.OrderShipped{Order: n.Order},
		Channels: []any{
			waha.Message{Text: fmt.Sprintf("Order #%d has shipped.", n.Order.ID)},
		},
	}, nil
}
```

A `Message` can also attach a file by URL (images go as photos, anything else as a document), or set its own `Connection` and `Session`:

```go
waha.Message{
	Text: "Here's your invoice.",
	File: &waha.RemoteFile{URL: invoiceURL, Mimetype: "application/pdf", Filename: "invoice.pdf"},
}
```

Queued notifications retry on connection errors, 5xx responses, and 408, 409 and 429. Any other 4xx (a bad chat ID or a missing session, say) won't be retried.

The channel ignores the body of WAHA's reply. Its shape depends on the WAHA engine, and a reply that didn't decode would otherwise fail a message WhatsApp already accepted and trigger a duplicate send.

## Testing

Fake WAHA with Laravel's HTTP fake:

```go
func TestNotifiesTheCustomer(t *testing.T) {
	client := tests.New(t)
	fake := httpclienttest.New(client).
		Respond("waha.example.com/*", httpclienttest.JSON(map[string]any{"id": "true_1@c.us_ABC"}))

	client.Post("/orders/1/ship", nil).AssertOK()

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.HasSuffix(req.URL, "/api/sendText") && req.Data()["chatId"] == "60123456789@c.us"
	})
}
```

To check that a notification was sent without looking at the HTTP request, use `notificationtest`.

## Webhooks

WAHA's webhook payloads are generated too (`waha.WahaWebhookMessage`, `waha.WahaWebhookSessionStatus` and so on). Decode them in your own `app.Bare` route.

## Regenerating the client

The client comes from `openapi/waha.openapi.json` (WAHA 2026.9.2). To update it, replace that file and run:

```shell
python3 scripts/generate.py go openapi/waha.openapi.json .
```

`laravel-waha-rs` uses the same generator script, so the two SDKs name things the same way.

## Testing this package

```shell
go test ./...
```

To check that the generated types decode a real server's payloads (read-only, sends nothing):

```shell
WAHA_LIVE_URL=https://waha.example.com WAHA_LIVE_KEY=... WAHA_LIVE_SESSION=default \
    go test -tags live -run Live -v ./...
```

## License

MIT. See [LICENSE.md](LICENSE.md).
