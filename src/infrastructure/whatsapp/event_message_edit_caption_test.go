package whatsapp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func TestBuildEventPayloadEditedBody(t *testing.T) {
	want := "after edited"
	doc := &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{Caption: &want}}
	for name, edited := range map[string]*waE2E.Message{
		"conversation":     {Conversation: &want},
		"extended text":    {ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: &want}},
		"image caption":    {ImageMessage: &waE2E.ImageMessage{Caption: &want}},
		"video caption":    {VideoMessage: &waE2E.VideoMessage{Caption: &want}},
		"document caption": doc,
		"wrapped document": {DocumentWithCaptionMessage: &waE2E.FutureProofMessage{Message: doc}},
	} {
		t.Run(name, func(t *testing.T) {
			event, payload, err := buildEventPayload(context.Background(), nil, &events.Message{
				Info: types.MessageInfo{ID: "EDIT-1", MessageSource: types.MessageSource{
					Chat: types.NewJID("123", types.DefaultUserServer), Sender: types.NewJID("123", types.DefaultUserServer),
				}},
				Message: &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
					Type:          protoProtocolMessageType(waE2E.ProtocolMessage_MESSAGE_EDIT),
					Key:           &waCommon.MessageKey{ID: protoString("ORIGINAL-1")},
					EditedMessage: edited,
				}},
			})
			assert.NoError(t, err)
			assert.Equal(t, EventTypeMessageEdited, event)
			assert.Equal(t, "ORIGINAL-1", payload["original_message_id"])
			assert.Equal(t, want, payload["body"])
		})
	}
}
