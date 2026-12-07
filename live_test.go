//go:build live

// Read-only checks against a real WAHA server. They decode real payloads
// into the generated types and never send a message:
//
//	WAHA_LIVE_URL=https://waha.example.com WAHA_LIVE_KEY=... WAHA_LIVE_SESSION=default \
//		go test -tags live -run Live -v ./...
package waha_test

import (
	"os"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	waha "github.com/chengkangzai/laravel-waha-go"
)

func TestLiveReadOnlyEndpointsDecode(t *testing.T) {
	url := os.Getenv("WAHA_LIVE_URL")
	if url == "" {
		t.Skip("WAHA_LIVE_URL isn't set")
	}
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{waha.New()}},
		laraveltest.Env(map[string]string{
			"WAHA_BASE_URL": url,
			"WAHA_API_KEY":  os.Getenv("WAHA_LIVE_KEY"),
			"WAHA_SESSION":  os.Getenv("WAHA_LIVE_SESSION"),
		}))
	ctx := client.Context()
	w := waha.From(ctx)

	check := func(name string, err error, summary any) {
		t.Helper()
		if err != nil {
			t.Errorf("%s: %v", name, err)
			return
		}
		t.Logf("%s: ok (%v)", name, summary)
	}

	sessions, err := w.Sessions.List(ctx, nil)
	check("Sessions.List", err, len(sessions))

	session, err := w.Sessions.Get(ctx, nil)
	check("Sessions.Get", err, session.Status)

	me, err := w.Sessions.GetMe(ctx)
	check("Sessions.GetMe", err, me.ID != "")

	_, err = w.Profile.GetMyProfile(ctx)
	check("Profile.GetMyProfile", err, "decoded")

	chats, err := w.Chats.GetChatsOverview(ctx, &waha.ChatsGetChatsOverviewParams{Limit: waha.Ptr[int64](3)})
	check("Chats.GetChatsOverview", err, len(chats))

	if len(chats) > 0 {
		messages, err := w.Chats.GetChatMessages(ctx, chats[0].ID, &waha.ChatsGetChatMessagesParams{
			Limit:         waha.Ptr[int64](3),
			DownloadMedia: waha.Ptr(false),
		})
		check("Chats.GetChatMessages", err, len(messages))
		for _, m := range messages {
			if m.ID == "" {
				t.Errorf("a message decoded without an id")
			}
		}
	}

	labels, err := w.Labels.GetAll(ctx)
	check("Labels.GetAll", err, len(labels))

	groups, err := w.Groups.GetGroupsCount(ctx)
	check("Groups.GetGroupsCount", err, groups.Count)

	env, err := w.Observability.Get(ctx)
	check("Observability.Get", err, env.Version)
}
