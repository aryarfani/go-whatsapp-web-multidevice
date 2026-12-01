package whatsapp

import (
	"context"
	"time"

	"github.com/aldinokemal/go-whatsapp-web-multidevice/pkg/utils"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
)

const EventTypeMessageScheduled = "message.scheduled"

// sendScheduledResendFn is replaced in tests.
var sendScheduledResendFn = func(ctx context.Context, client *whatsmeow.Client, evt *events.Message) error {
	_, err := client.SendPeerMessage(ctx, client.BuildUnavailableMessageRequest(evt.Info.Chat, evt.Info.Sender, evt.Info.ID))
	return err
}

// handleScheduledMessage reports whether evt belongs to a message scheduled in the
// phone app and must not continue as a normal message (stored or forwarded).
//
// WhatsApp delivers a scheduled message to linked devices only as an encrypted
// placeholder. The account's own phone returns the plain message and its send time
// when asked to resend it; that answer arrives as an events.Message with
// UnavailableRequestID set and is forwarded as message.scheduled. Only the
// account's own scheduled messages can be revealed.
func handleScheduledMessage(ctx context.Context, evt *events.Message, client *whatsmeow.Client) bool {
	if evt == nil || client == nil || evt.Message == nil {
		return false
	}
	if reveal := utils.UnwrapMessage(evt.Message).GetConditionalRevealMessage(); reveal != nil &&
		reveal.GetConditionalRevealMessageType() == waE2E.ConditionalRevealMessage_SCHEDULED_MESSAGE {
		if !evt.Info.IsFromMe {
			return false
		}
		go func() {
			reqCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
			defer cancel()
			if err := sendScheduledResendFn(reqCtx, client, evt); err != nil {
				log.Warnf("Failed to request scheduled message resend for %s: %v", sanitizeLogText(evt.Info.ID), err)
			}
		}()
		return true
	}

	payload, ok := scheduledMessagePayload(evt)
	if !ok {
		return false
	}
	go func() {
		webhookCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if err := forwardScheduledMessage(webhookCtx, client, payload); err != nil {
			log.Errorf("Failed to forward scheduled message to webhook: %v", err)
		}
	}()
	return true
}

func forwardScheduledMessage(ctx context.Context, client *whatsmeow.Client, payload map[string]any) error {
	deviceID := ""
	if client.Store != nil && client.Store.ID != nil {
		deviceID = NormalizeJIDFromLID(ctx, client.Store.ID.ToNonAD(), client).ToNonAD().String()
	}
	return forwardPayloadToConfiguredWebhooks(ctx, map[string]any{
		"event":     EventTypeMessageScheduled,
		"device_id": deviceID,
		"payload":   payload,
	}, EventTypeMessageScheduled)
}

// scheduledMessagePayload builds the message.scheduled payload from a resend answer
// that carries scheduled-message metadata. Keys and decrypt secrets are never copied.
func scheduledMessagePayload(evt *events.Message) (map[string]any, bool) {
	if evt.UnavailableRequestID == "" || evt.SourceWebMsg == nil {
		return nil, false
	}
	key := evt.SourceWebMsg.GetKey()
	meta := evt.SourceWebMsg.GetScheduledMessageMetadata()
	if key == nil || meta == nil || !key.GetFromMe() || key.GetID() == "" || key.GetRemoteJID() == "" {
		return nil, false
	}
	messageType, body := scheduledMessageContent(utils.UnwrapMessage(evt.Message))
	return map[string]any{
		"id":           key.GetID(),
		"chat_id":      key.GetRemoteJID(),
		"from_me":      true,
		"type":         messageType,
		"body":         body,
		"scheduled_at": time.Unix(int64(meta.GetScheduledTime()), 0).UTC().Format(time.RFC3339),
	}, true
}

func scheduledMessageContent(msg *waE2E.Message) (string, string) {
	switch {
	case msg == nil:
		return "other", ""
	case msg.GetConversation() != "":
		return "text", msg.GetConversation()
	case msg.GetExtendedTextMessage() != nil:
		return "text", msg.GetExtendedTextMessage().GetText()
	case msg.GetImageMessage() != nil:
		return "image", msg.GetImageMessage().GetCaption()
	case msg.GetVideoMessage() != nil:
		return "video", msg.GetVideoMessage().GetCaption()
	case msg.GetDocumentMessage() != nil:
		return "document", msg.GetDocumentMessage().GetCaption()
	case msg.GetAudioMessage() != nil:
		return "audio", ""
	case msg.GetStickerMessage() != nil:
		return "sticker", ""
	}
	return "other", ""
}
