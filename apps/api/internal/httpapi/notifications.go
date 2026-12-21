package httpapi

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"strings"

	"github.com/openclaw/clickclack/apps/api/internal/store"
)

// PushNotification is one alert for one recipient. Pushover reads the
// recipient key, the title, and the message. The web push notifier reads the
// title and the rest and ignores the key; it is handed no message, because it
// reads the text from the stored message when the push is sent.
type PushNotification struct {
	RecipientKey  string
	Title         string
	Message       string
	UserID        string
	MessageID     string
	Tag           string
	URL           string
	ReadPath      string
	ReadSeq       int64
	OpenURL       string
	Subscriptions []store.PushSubscriptionTarget
}

type PushNotifier interface {
	Notify(ctx context.Context, notification PushNotification) error
}

func (s *Server) notifyMessageCreated(ctx context.Context, message store.Message, mentionedUserIDs []string) {
	if s.pushNotifier == nil && s.webPushNotifier == nil {
		return
	}
	recipients, err := s.store.ListPushNotificationRecipients(ctx, message.ID, mentionedUserIDs)
	if err != nil {
		log.Printf("push notification recipient lookup failed: %v", err)
		return
	}
	place := s.notificationPlace(ctx, message)
	for _, recipient := range recipients {
		if !s.canNotifyMessageRecipient(ctx, message, recipient.UserID) {
			continue
		}
		if s.pushNotifier != nil && recipient.PushoverUserKey != "" {
			notification := PushNotification{
				RecipientKey: recipient.PushoverUserKey,
				Title:        notificationTitle(message),
				Message:      notificationBody(message),
			}
			if err := s.pushNotifier.Notify(ctx, notification); err != nil {
				log.Printf("push notification failed for user %s: %v", recipient.UserID, err)
			}
		}
		if s.webPushNotifier == nil {
			continue
		}
		subscriptions := currentKeySubscriptions(recipient.Subscriptions, s.webPushKeyID)
		if len(subscriptions) == 0 {
			continue
		}
		notification := PushNotification{
			UserID:        recipient.UserID,
			MessageID:     message.ID,
			Title:         webPushTitle(message, place),
			Tag:           webPushTag(message),
			URL:           webPushURL(message),
			Subscriptions: subscriptions,
		}
		notification.ReadPath, notification.ReadSeq = webPushRead(message)
		notification.OpenURL = s.webPushOpenURL(message)
		if err := s.webPushNotifier.Notify(ctx, notification); err != nil {
			log.Printf("web push notification failed for user %s: %v", recipient.UserID, err)
		}
	}
}

// currentKeySubscriptions drops the devices registered under a key the server
// no longer signs with. Their push service refuses every push, so a request
// would only spend a worker; opening the app replaces the subscription.
func currentKeySubscriptions(targets []store.PushSubscriptionTarget, keyID string) []store.PushSubscriptionTarget {
	current := make([]store.PushSubscriptionTarget, 0, len(targets))
	for _, target := range targets {
		if !store.PushKeyRetired(target.KeyID, keyID) {
			current = append(current, target)
		}
	}
	return current
}

// notificationPlace resolves the channel a message was posted in once per
// message. The author is a member wherever they can post, so their view is the
// cheapest one to ask with.
func (s *Server) notificationPlace(ctx context.Context, message store.Message) store.Channel {
	if s.webPushNotifier == nil || message.ChannelID == "" {
		return store.Channel{}
	}
	channel, err := s.store.GetChannel(ctx, message.ChannelID, message.AuthorID)
	if err != nil {
		return store.Channel{}
	}
	return channel
}

// webPushTitle matches the title the in-page notification uses, so a device
// that sees both paths reads one sentence, not two shapes of it. An author
// without a name reads as the product, as it does in the page, never as an
// internal id on a lock screen.
func webPushTitle(message store.Message, place store.Channel) string {
	author := "ClickClack"
	if message.Author != nil && strings.TrimSpace(message.Author.DisplayName) != "" {
		author = message.Author.DisplayName
	}
	if title := channelDisplayTitle(place); title != "" {
		return author + " in #" + title
	}
	if message.DirectConversationID != "" {
		return author + " in Direct message"
	}
	// A channel that could not be read names nobody rather than claiming to
	// be a conversation it is not.
	return author
}

// webPushBody is the text a push carries. The notifier builds it from the
// message as it reads at send time, so an edit made while the push waited is
// what the phone shows; the sender truncates it.
func webPushBody(message store.Message) string {
	body := strings.TrimSpace(message.Body)
	if body == "" {
		return "New message"
	}
	return body
}

// webPushTag matches the tag the in-page notification uses so a device showing
// both collapses them into one.
func webPushTag(message store.Message) string {
	return "clickclack:" + message.ID
}

// webPushURL pairs storage IDs so the route API can canonicalize the target.
// Thread routes are allocated lazily when the recipient opens the root.
func webPushURL(message store.Message) string {
	target := message.ChannelID
	if message.DirectConversationID != "" {
		target = message.DirectConversationID
	}
	if message.ParentMessageID != nil && message.ThreadRootID != "" {
		target = message.ThreadRootID
	}
	if message.WorkspaceID == "" || target == "" {
		return "/app"
	}
	return "/app/" + url.PathEscape(message.WorkspaceID) + "/" + url.PathEscape(target)
}

// webPushOpenURL is the outside page the operator configured for the message's
// channel, replies in its threads included, or nothing. It is looked up by the
// channel's id alone: nothing a member or a bot writes, in a message or in the
// channel's name, can choose where a tap goes.
func (s *Server) webPushOpenURL(message store.Message) string {
	if message.ChannelID == "" {
		return ""
	}
	return s.webPushLinks[message.ChannelID]
}

// webPushRead names the read-marker call that marks the conversation read
// through this message: the channel's or the DM's, at the message's sequence.
// A thread reply has no conversation sequence of its own, so it gets none, and
// its notification no "Mark as read" action.
func webPushRead(message store.Message) (string, int64) {
	if message.ParentMessageID != nil || message.ChannelSeq == nil || *message.ChannelSeq <= 0 {
		return "", 0
	}
	if message.DirectConversationID != "" {
		return "/api/dms/" + url.PathEscape(message.DirectConversationID) + "/read", *message.ChannelSeq
	}
	if message.ChannelID != "" {
		return "/api/channels/" + url.PathEscape(message.ChannelID) + "/read", *message.ChannelSeq
	}
	return "", 0
}

func channelDisplayTitle(channel store.Channel) string {
	if channel.DisplayTitle != nil && strings.TrimSpace(*channel.DisplayTitle) != "" {
		return strings.TrimSpace(*channel.DisplayTitle)
	}
	return strings.TrimSpace(channel.Name)
}

func messageEventMentionedUserIDs(events []store.Event) []string {
	for _, event := range events {
		if event.Type == "message.created" || event.Type == "thread.reply_created" {
			return event.MentionedUserIDs
		}
	}
	return nil
}

func (s *Server) canNotifyMessageRecipient(ctx context.Context, message store.Message, userID string) bool {
	_, err := s.store.GetMessage(ctx, message.ID, userID)
	return err == nil
}

func notificationTitle(message store.Message) string {
	if message.DirectConversationID != "" {
		return "ClickClack DM"
	}
	if message.ParentMessageID != nil {
		return "ClickClack thread"
	}
	return "ClickClack"
}

func notificationBody(message store.Message) string {
	author := message.AuthorID
	if message.Author != nil && strings.TrimSpace(message.Author.DisplayName) != "" {
		author = message.Author.DisplayName
	}
	body := strings.TrimSpace(message.Body)
	bodyRunes := []rune(body)
	if len(bodyRunes) > 500 {
		body = string(bodyRunes[:500]) + "..."
	}
	if body == "" {
		return fmt.Sprintf("%s sent a message", author)
	}
	return fmt.Sprintf("%s: %s", author, body)
}
