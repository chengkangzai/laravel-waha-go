package waha

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/notification"
)

// Notifiable receives WhatsApp notifications. WahaChatID returns the chat
// to message, like "60123456789@c.us" for a person or "...@g.us" for a
// group. Returning "" skips the WhatsApp message for that notifiable.
//
// [ChatID] turns a phone number into a chat ID.
type Notifiable interface {
	WahaChatID() string
}

// Message is a WhatsApp message sent through the "waha" notification
// channel. Add it to a notification's Channels:
//
//	Channels: []any{waha.Message{Text: "Your order has shipped."}},
type Message struct {
	// Text is the message, or the caption when File is set.
	Text string `json:"text"`
	// File attaches a file by URL. Images (image/*) are sent as photos,
	// anything else as a document.
	File *RemoteFile `json:"file,omitempty"`
	// Connection names a connection from Config.Connections. Empty uses
	// the default connection.
	Connection string `json:"connection,omitempty"`
	// Session overrides the connection's WAHA session.
	Session string `json:"session,omitempty"`
	// LinkPreview turns WhatsApp's link preview on or off for text
	// messages. WAHA's default (on) applies when it is nil.
	LinkPreview *bool `json:"linkPreview,omitempty"`
}

// Validate checks the message before Laravel queues or sends it.
func (m Message) Validate() error {
	if strings.TrimSpace(m.Text) == "" && m.File == nil {
		return errors.New("waha: a message needs Text or a File")
	}
	if m.File != nil && (m.File.URL == "" || m.File.Mimetype == "") {
		return errors.New("waha: a message's File needs a URL and a Mimetype")
	}
	// WhatsApp rejects text messages longer than 65,536 characters.
	if len([]rune(m.Text)) > 65536 {
		return errors.New("waha: a WhatsApp message holds at most 65,536 characters")
	}
	return nil
}

// Channel sends [Message] notifications through WAHA. The package registers
// it, so applications that install waha.New() may send through it.
var Channel = notification.NewChannel("waha", Notifiable.WahaChatID, send)

func send(ctx context.Context, chatID string, m Message) error {
	client, err := From(ctx).Connection(m.Connection)
	if err != nil {
		return err
	}
	if m.Session != "" {
		client = client.Session(m.Session)
	}

	// Send through the raw request and ignore WAHA's answer: the answer's
	// shape differs between WAHA engines, and a body that doesn't decode
	// must not fail (and so retry) a message WhatsApp already accepted.
	session := client.SessionName()
	var path string
	var body any
	switch {
	case m.File == nil:
		path = "/api/sendText"
		body = MessageTextRequest{ChatID: chatID, Text: m.Text, LinkPreview: m.LinkPreview, Session: session}
	case strings.HasPrefix(m.File.Mimetype, "image/"):
		path = "/api/sendImage"
		body = MessageImageRequest{ChatID: chatID, File: *m.File, Caption: m.Text, Session: session}
	default:
		path = "/api/sendFile"
		body = MessageFileRequest{ChatID: chatID, File: *m.File, Caption: m.Text, Session: session}
	}
	_, err = client.HTTP().JSON(body).Post(ctx, path)
	return err
}

// ChatID turns a phone number into a WhatsApp chat ID, dropping spaces,
// dashes, brackets, and a leading +. "+60 12-345 6789" becomes
// "60123456789@c.us". A value that already has an @ is returned as is.
func ChatID(phone string) string {
	if strings.Contains(phone, "@") {
		return phone
	}
	var b strings.Builder
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return b.String() + "@c.us"
}
