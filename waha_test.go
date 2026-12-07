package waha_test

import (
	"errors"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclient"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"

	waha "github.com/chengkangzai/laravel-waha-go"
)

var testEnv = map[string]string{
	"WAHA_BASE_URL": "https://waha.test",
	"WAHA_API_KEY":  "secret",
}

func newApp(t testing.TB, pkg *waha.Waha, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	if pkg == nil {
		pkg = waha.New()
	}
	with = append([]laraveltest.Option{laraveltest.Env(testEnv)}, with...)
	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, with...)
}

func TestSendTextPostsToWahaWithTheKeyAndDefaultSession(t *testing.T) {
	client := newApp(t, nil)
	fake := httpclienttest.New(client).
		Respond("waha.test/api/sendText", httpclienttest.JSON(map[string]any{"id": "true_60123@c.us_ABC"})).
		PreventStrayRequests()

	msg, err := waha.From(client.Context()).Chatting.SendText(client.Context(), waha.MessageTextRequest{
		ChatID: "60123456789@c.us",
		Text:   "Hello",
	})
	if err != nil {
		t.Fatal(err)
	}
	if msg.ID != "true_60123@c.us_ABC" {
		t.Fatalf("got message id %q", msg.ID)
	}

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()
		return req.Method == "POST" &&
			req.URL == "https://waha.test/api/sendText" &&
			req.HasHeader("X-Api-Key", "secret") &&
			data["chatId"] == "60123456789@c.us" &&
			data["text"] == "Hello" &&
			data["session"] == "default"
	})
}

func TestPathSessionComesFromTheClientAndCanBeOverridden(t *testing.T) {
	client := newApp(t, nil, laraveltest.Env(map[string]string{"WAHA_SESSION": "main"}))
	fake := httpclienttest.New(client).
		Respond("waha.test/*", httpclienttest.JSON(map[string]any{"name": "x", "status": "WORKING"}))

	ctx := client.Context()
	if _, err := waha.From(ctx).Sessions.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := waha.From(ctx).Session("sales").Sessions.Stop(ctx); err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.URL == "https://waha.test/api/sessions/main/start"
	})
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.URL == "https://waha.test/api/sessions/sales/stop"
	})
}

func TestQueryParametersAreEncoded(t *testing.T) {
	client := newApp(t, nil)
	fake := httpclienttest.New(client).Respond("waha.test/*", httpclienttest.JSON([]any{}))

	ctx := client.Context()
	_, err := waha.From(ctx).Chats.GetChats(ctx, &waha.ChatsGetChatsParams{
		Limit:  waha.Ptr[int64](20),
		SortBy: "conversationTimestamp",
	})
	if err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.HasPrefix(req.URL, "https://waha.test/api/default/chats?") &&
			strings.Contains(req.URL, "limit=20") &&
			strings.Contains(req.URL, "sortBy=conversationTimestamp")
	})
}

func TestPathParametersAreEscaped(t *testing.T) {
	client := newApp(t, nil)
	fake := httpclienttest.New(client).Respond("waha.test/*", httpclienttest.Status(200))

	ctx := client.Context()
	if _, err := waha.From(ctx).Chats.DeleteChat(ctx, "../admin"); err != nil {
		t.Fatal(err)
	}
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Method == "DELETE" && req.URL == "https://waha.test/api/default/chats/..%2Fadmin"
	})
}

func TestFailedStatusesAreErrors(t *testing.T) {
	client := newApp(t, nil)
	httpclienttest.New(client).Respond("waha.test/*",
		httpclienttest.JSON(map[string]any{"message": "Session not found"}).WithStatus(404))

	ctx := client.Context()
	_, err := waha.From(ctx).Sessions.Start(ctx)

	var status *httpclient.StatusError
	if !errors.As(err, &status) || status.Response.Status != 404 {
		t.Fatalf("got %v, want a 404 StatusError", err)
	}
}

func TestNamedConnectionsUseTheirOwnHostKeyAndSession(t *testing.T) {
	pkg := waha.New(func(cfg *waha.Config) {
		cfg.Connections = map[string]waha.Connection{
			"marketing": {BaseURL: "https://waha-2.test/", Session: "promo"},
		}
	})
	client := newApp(t, pkg)
	fake := httpclienttest.New(client).Respond("*", httpclienttest.JSON(map[string]any{}))

	ctx := client.Context()
	marketing, err := waha.From(ctx).Connection("marketing")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := marketing.Chatting.SendText(ctx, waha.MessageTextRequest{ChatID: "1@c.us", Text: "hi"}); err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.URL == "https://waha-2.test/api/sendText" &&
			req.HasHeader("X-Api-Key", "secret") && // falls back to the default key
			req.Data()["session"] == "promo"
	})

	if _, err := waha.From(ctx).Connection("missing"); err == nil {
		t.Fatal("want an error for an unknown connection")
	}
}

func TestAnInvalidBaseURLStopsTheApplication(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(map[string]string{"WAHA_BASE_URL": "waha.test"}),
		Packages: []laravel.Package{waha.New()},
	})
	if err == nil || !strings.Contains(err.Error(), "isn't an http(s) URL") {
		t.Fatalf("got %v, want an error about the URL", err)
	}
}

func TestRequestsFailClearlyWithoutABaseURL(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{waha.New()}})
	httpclienttest.New(client)

	ctx := client.Context()
	_, err := waha.From(ctx).Sessions.Start(ctx)
	if !errors.Is(err, waha.ErrNotConfigured) {
		t.Fatalf("got %v, want ErrNotConfigured", err)
	}
}

type user struct{ Phone string }

func (u *user) WahaChatID() string { return waha.ChatID(u.Phone) }

type orderShipped struct{ File *waha.RemoteFile }

func (n orderShipped) Messages(*user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{waha.Message{Text: "Your order has shipped.", File: n.File}}}, nil
}

func TestTheNotificationChannelSendsAWhatsAppMessage(t *testing.T) {
	client := newApp(t, nil)
	fake := httpclienttest.New(client).Respond("waha.test/*", httpclienttest.JSON(map[string]any{}))

	ctx := client.Context()
	if err := notification.Send(ctx, orderShipped{}, &user{Phone: "+60 12-345 6789"}); err != nil {
		t.Fatal(err)
	}
	invoice := &waha.RemoteFile{URL: "https://example.com/invoice.pdf", Mimetype: "application/pdf"}
	if err := notification.Send(ctx, orderShipped{File: invoice}, &user{Phone: "60111"}); err != nil {
		t.Fatal(err)
	}
	// A user without a phone number gets no WhatsApp message.
	if err := notification.Send(ctx, orderShipped{}, &user{}); err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.URL == "https://waha.test/api/sendText" &&
			req.Data()["chatId"] == "60123456789@c.us" &&
			req.Data()["text"] == "Your order has shipped."
	})
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		file, _ := req.Data()["file"].(map[string]any)
		return req.URL == "https://waha.test/api/sendFile" &&
			req.Data()["caption"] == "Your order has shipped." &&
			file["url"] == "https://example.com/invoice.pdf"
	})
	fake.AssertSentCount(2)
}

func TestMessagesAreValidated(t *testing.T) {
	if err := (waha.Message{}).Validate(); err == nil {
		t.Fatal("want an error for an empty message")
	}
	if err := (waha.Message{Text: "hi"}).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestChatID(t *testing.T) {
	cases := map[string]string{
		"+60 12-345 6789": "60123456789@c.us",
		"120363@g.us":     "120363@g.us",
		"":                "",
	}
	for in, want := range cases {
		if got := waha.ChatID(in); got != want {
			t.Errorf("ChatID(%q) = %q, want %q", in, got, want)
		}
	}
}
