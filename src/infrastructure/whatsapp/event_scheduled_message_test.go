package whatsapp

import (
	"context"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waWeb"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func scheduledPlaceholderEvent(fromMe bool) *events.Message {
	return &events.Message{
		Info: types.MessageInfo{
			ID:            "AC49BC4569A26D12C9315862E523196C",
			MessageSource: types.MessageSource{Chat: types.NewJID("120363431916287067", types.GroupServer), IsFromMe: fromMe},
		},
		Message: &waE2E.Message{ConditionalRevealMessage: &waE2E.ConditionalRevealMessage{
			ConditionalRevealMessageType: waE2E.ConditionalRevealMessage_SCHEDULED_MESSAGE.Enum(),
		}},
	}
}

func scheduledAnswerEvent(fromMe bool, withMeta bool) *events.Message {
	web := &waWeb.WebMessageInfo{Key: &waCommon.MessageKey{
		RemoteJID: proto.String("120363431916287067@g.us"), FromMe: proto.Bool(fromMe), ID: proto.String("AC0B91E7031918CEDC04AAF025B0ABAD"),
	}}
	if withMeta {
		web.ScheduledMessageMetadata = &waWeb.ScheduledMessageMetadata{
			RevealKeyID: proto.String("KEYID"), RevealKey: []byte("secret"), ScheduledTime: proto.Uint64(1796094060),
		}
	}
	return &events.Message{
		UnavailableRequestID: "3EB0B21D863A2B6F74B571",
		SourceWebMsg:         web,
		Message:              &waE2E.Message{Conversation: proto.String("ada yg bisam")},
	}
}

func TestHandleScheduledMessage_OwnPlaceholderRequestsResendOnce(t *testing.T) {
	called := make(chan string, 2)
	original := sendScheduledResendFn
	sendScheduledResendFn = func(_ context.Context, _ *whatsmeow.Client, evt *events.Message) error {
		called <- evt.Info.ID
		return nil
	}
	t.Cleanup(func() { sendScheduledResendFn = original })

	if !handleScheduledMessage(context.Background(), scheduledPlaceholderEvent(true), &whatsmeow.Client{}) {
		t.Fatal("own placeholder must be swallowed")
	}
	select {
	case id := <-called:
		if id != "AC49BC4569A26D12C9315862E523196C" {
			t.Fatalf("unexpected id %s", id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("resend was not requested")
	}
	if len(called) != 0 {
		t.Fatal("resend requested more than once")
	}
}

func TestHandleScheduledMessage_OthersPlaceholderIsLeftAlone(t *testing.T) {
	original := sendScheduledResendFn
	sendScheduledResendFn = func(context.Context, *whatsmeow.Client, *events.Message) error {
		t.Error("must not request a resend for another person's message")
		return nil
	}
	t.Cleanup(func() { sendScheduledResendFn = original })

	if handleScheduledMessage(context.Background(), scheduledPlaceholderEvent(false), &whatsmeow.Client{}) {
		t.Fatal("another person's placeholder must follow the normal path")
	}
}

func TestScheduledMessagePayload(t *testing.T) {
	payload, ok := scheduledMessagePayload(scheduledAnswerEvent(true, true))
	if !ok {
		t.Fatal("expected a payload")
	}
	want := map[string]any{
		"id": "AC0B91E7031918CEDC04AAF025B0ABAD", "chat_id": "120363431916287067@g.us", "from_me": true,
		"type": "text", "body": "ada yg bisam", "scheduled_at": "2026-12-01T03:01:00Z",
	}
	if len(payload) != len(want) {
		t.Fatalf("unexpected keys: %v", payload)
	}
	for k, v := range want {
		if payload[k] != v {
			t.Fatalf("%s = %v, want %v", k, payload[k], v)
		}
	}
}

func TestScheduledMessagePayload_IgnoresOtherAnswers(t *testing.T) {
	cases := map[string]*events.Message{
		"no metadata (placeholder again)": scheduledAnswerEvent(true, false),
		"someone else's message":          scheduledAnswerEvent(false, true),
		"not a resend answer":             {SourceWebMsg: scheduledAnswerEvent(true, true).SourceWebMsg},
	}
	for name, evt := range cases {
		if _, ok := scheduledMessagePayload(evt); ok {
			t.Fatalf("%s must not produce a scheduled payload", name)
		}
	}
}

func TestScheduledMessageContent_ImageUsesCaption(t *testing.T) {
	typ, body := scheduledMessageContent(&waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: proto.String("Yo man")}})
	if typ != "image" || body != "Yo man" {
		t.Fatalf("got %s %q", typ, body)
	}
}

func TestForwardScheduledMessage_SendsMessageScheduledEvent(t *testing.T) {
	captured := captureGroupWebhooks(t)
	payload, _ := scheduledMessagePayload(scheduledAnswerEvent(true, true))

	if err := forwardScheduledMessage(context.Background(), &whatsmeow.Client{}, payload); err != nil {
		t.Fatal(err)
	}
	if len(*captured) != 1 || (*captured)[0].event != EventTypeMessageScheduled || (*captured)[0].payload["body"] != "ada yg bisam" {
		t.Fatalf("unexpected webhooks: %+v", *captured)
	}
}
