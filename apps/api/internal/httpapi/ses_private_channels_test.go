package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/openclaw/clickclack/apps/api/internal/realtime"
	"github.com/openclaw/clickclack/apps/api/internal/store"
)

func TestPrivateChannelCreationAutoBotSeedingAndAudienceControl(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st := newEmptyHTTPStore(t)

	ses, err := st.EnsureBootstrap(ctx, "Ses", "ses@example.test")
	if err != nil {
		t.Fatal(err)
	}
	workspaces, err := st.ListWorkspaces(ctx, ses.ID)
	if err != nil {
		t.Fatal(err)
	}
	wsID := workspaces[0].ID

	laura, err := st.CreateUser(ctx, store.CreateUserInput{
		DisplayName: "Laura",
		Email:       "laura@example.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddWorkspaceMember(ctx, wsID, laura.ID, "member"); err != nil {
		t.Fatal(err)
	}

	gordy, gordyToken, err := st.CreateBot(ctx, store.CreateBotInput{
		WorkspaceID: wsID,
		OwnerUserID: ses.ID,
		CreatedBy:   ses.ID,
		DisplayName: "Gordy",
		Handle:      "gordy",
		Scopes:      []string{"workspaces:read", "channels:read", "channels:write", "messages:read", "messages:write"},
	})
	if err != nil {
		t.Fatal(err)
	}
	laundry, laundryToken, err := st.CreateBot(ctx, store.CreateBotInput{
		WorkspaceID: wsID,
		OwnerUserID: ses.ID,
		CreatedBy:   ses.ID,
		DisplayName: "Laundry",
		Handle:      "laundry",
		Scopes:      []string{"workspaces:read", "channels:read", "messages:read", "messages:write"},
	})
	if err != nil {
		t.Fatal(err)
	}

	api := New(st, realtime.NewHub(), Options{})
	server := httptest.NewServer(api.Handler())
	t.Cleanup(server.Close)

	doJSON := func(method, path, userID, botToken string, payload any) *http.Response {
		t.Helper()
		var body bytes.Buffer
		if payload != nil {
			if err := json.NewEncoder(&body).Encode(payload); err != nil {
				t.Fatal(err)
			}
		}
		req, err := http.NewRequest(method, server.URL+path, &body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if botToken != "" {
			req.Header.Set("Authorization", "Bearer "+botToken)
		} else {
			req.Header.Set("X-ClickClack-User", userID)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// 1. Human creates a private channel: restricted atomically to creator + all workspace bots.
	resp := doJSON(http.MethodPost, "/api/workspaces/"+wsID+"/channels", ses.ID, "", map[string]any{
		"name": "anniversary-2027",
		"kind": "private",
	})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating private channel, got %d", resp.StatusCode)
	}
	var created struct {
		Channel store.Channel `json:"channel"`
		Event   store.Event   `json:"event"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if created.Channel.Kind != "private" {
		t.Fatalf("expected kind=private, got %q", created.Channel.Kind)
	}
	lauraEvents, err := st.ListEventsAfter(ctx, wsID, laura.ID, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range lauraEvents {
		if ev.ID == created.Event.ID {
			t.Fatalf("channel.created leaked to non-invited human in event replay")
		}
	}
	for _, want := range []string{ses.ID, gordy.ID, laundry.ID} {
		evs, err := st.ListEventsAfter(ctx, wsID, want, "", 100)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(evs, func(ev store.Event) bool { return ev.ID == created.Event.ID }) {
			t.Fatalf("expected channel.created visible to %s", want)
		}
	}

	audience, err := st.GetChannelAudience(ctx, created.Channel.ID, ses.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !audience.Restricted {
		t.Fatal("expected private channel to be restricted in channel_audiences")
	}

	// Laura cannot see or read the private channel; bots can.
	lauraChannels, err := st.ListChannels(ctx, wsID, laura.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range lauraChannels {
		if ch.ID == created.Channel.ID {
			t.Fatal("private channel leaked in Laura's ListChannels")
		}
	}
	if resp := doJSON(http.MethodGet, "/api/channels/"+created.Channel.ID+"/messages", laura.ID, "", nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Laura reading private channel, got %d", resp.StatusCode)
	}
	if resp := doJSON(http.MethodPost, "/api/channels/"+created.Channel.ID+"/messages", "", gordyToken.Token, map[string]any{"body": "Surprise idea"}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for Gordy posting to private channel, got %d", resp.StatusCode)
	}

	// 2. A bot creates a private channel for Ses via member_ids (chat-cli / family_planner path).
	botResp := doJSON(http.MethodPost, "/api/workspaces/"+wsID+"/channels", "", gordyToken.Token, map[string]any{
		"name":       "laundry-debug",
		"kind":       "private",
		"member_ids": []string{ses.ID},
	})
	defer botResp.Body.Close()
	if botResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for bot creating private channel, got %d", botResp.StatusCode)
	}
	var botCreated struct {
		Channel store.Channel `json:"channel"`
	}
	if err := json.NewDecoder(botResp.Body).Decode(&botCreated); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetChannel(ctx, botCreated.Channel.ID, ses.ID); err != nil {
		t.Fatalf("Ses should see bot-created private channel: %v", err)
	}
	if _, err := st.GetChannel(ctx, botCreated.Channel.ID, laundry.ID); err != nil {
		t.Fatalf("existing workspace bot should see bot-created private channel: %v", err)
	}
	if _, err := st.GetChannel(ctx, botCreated.Channel.ID, laura.ID); err == nil {
		t.Fatal("Laura must not see bot-created private channel")
	}

	// 3. Owner excludes Gordy from laundry-debug via upstream PUT /audience while keeping Ses & Laundry.
	excludeResp := doJSON(http.MethodPut, "/api/channels/"+botCreated.Channel.ID+"/audience", ses.ID, "", map[string]any{
		"restricted":      true,
		"member_user_ids": []string{ses.ID, laundry.ID},
	})
	defer excludeResp.Body.Close()
	if excludeResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 excluding Gordy from laundry-debug, got %d", excludeResp.StatusCode)
	}
	if resp := doJSON(http.MethodGet, "/api/channels/"+botCreated.Channel.ID+"/messages", "", gordyToken.Token, nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for excluded Gordy, got %d", resp.StatusCode)
	}
	if resp := doJSON(http.MethodPost, "/api/hooks/mattermost/"+botCreated.Channel.ID, "", laundryToken.Token, map[string]any{"text": "watcher ok"}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for Laundry webhook in laundry-debug, got %d", resp.StatusCode)
	}

	// 4. A newly created bot automatically gets access to existing restricted channels.
	rook, _, err := st.CreateBot(ctx, store.CreateBotInput{
		WorkspaceID: wsID,
		OwnerUserID: ses.ID,
		CreatedBy:   ses.ID,
		DisplayName: "Rook",
		Handle:      "rook",
		Scopes:      []string{"channels:read", "messages:read"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetChannel(ctx, created.Channel.ID, rook.ID); err != nil {
		t.Fatalf("newly created bot should see existing private channel: %v", err)
	}

	// 5. Invalid channel kind is rejected.
	badKind := doJSON(http.MethodPost, "/api/workspaces/"+wsID+"/channels", ses.ID, "", map[string]any{
		"name": "weird-kind",
		"kind": "secret",
	})
	defer badKind.Body.Close()
	if badKind.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid channel kind, got %d", badKind.StatusCode)
	}
}
