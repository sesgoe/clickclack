package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/openclaw/clickclack/apps/api/internal/realtime"
	"github.com/openclaw/clickclack/apps/api/internal/store"
	"github.com/openclaw/clickclack/apps/api/internal/store/sqlite"
)

func TestPrivateChannelVisibilityAndBotAccess(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "private-channels.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	ses, err := st.EnsureBootstrap(ctx, "Ses", "ses@example.com")
	if err != nil {
		t.Fatal(err)
	}
	workspaces, err := st.ListWorkspaces(ctx, ses.ID)
	if err != nil {
		t.Fatal(err)
	}
	ws := workspaces[0]

	laura, err := st.CreateUser(ctx, store.CreateUserInput{DisplayName: "Laura", Email: "laura@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddWorkspaceMember(ctx, ws.ID, laura.ID, store.WorkspaceRoleMember); err != nil {
		t.Fatal(err)
	}

	gordy, gordyToken, err := st.CreateBot(ctx, store.CreateBotInput{
		WorkspaceID: ws.ID,
		CreatedBy:   ses.ID,
		DisplayName: "Gordy",
		Handle:      "gordy",
		TokenName:   "gordy",
		Scopes:      []string{"channels:read", "channels:write", "messages:read", "messages:write", "workspaces:read"},
	})
	if err != nil {
		t.Fatal(err)
	}

	sesSession, err := st.CreateSession(ctx, ses.ID)
	if err != nil {
		t.Fatal(err)
	}
	lauraSession, err := st.CreateSession(ctx, laura.ID)
	if err != nil {
		t.Fatal(err)
	}

	srv := New(st, realtime.NewHub(), Options{UploadDir: filepath.Join(t.TempDir(), "uploads")})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	doReq := func(method, path, bearer string, body any) *http.Response {
		t.Helper()
		var reader *bytes.Reader
		if body != nil {
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			reader = bytes.NewReader(raw)
		} else {
			reader = bytes.NewReader(nil)
		}
		req, err := http.NewRequest(method, ts.URL+path, reader)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+bearer)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// Ses creates a private channel.
	resp := doReq("POST", "/api/workspaces/"+ws.ID+"/channels", sesSession.Token, map[string]any{
		"name": "anniversary-2027",
		"kind": "private",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating private channel, got %d", resp.StatusCode)
	}
	var created struct {
		Channel store.Channel `json:"channel"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if created.Channel.Kind != "private" {
		t.Fatalf("expected kind=private, got %q", created.Channel.Kind)
	}

	// Post a secret message inside the private channel.
	resp = doReq("POST", "/api/channels/"+created.Channel.ID+"/messages", sesSession.Token, map[string]any{
		"body": "secret anniversary surprise plan",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 posting to private channel, got %d", resp.StatusCode)
	}
	var posted struct {
		Message store.Message `json:"message"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&posted); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	// Laura must NOT see the private channel in channel list, messages, search, or push recipients.
	lauraChannels, err := st.ListChannels(ctx, ws.ID, laura.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range lauraChannels {
		if ch.ID == created.Channel.ID {
			t.Fatal("private channel leaked in Laura's ListChannels")
		}
	}

	resp = doReq("GET", "/api/channels/"+created.Channel.ID+"/messages", lauraSession.Token, nil)
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("expected non-200 for Laura reading private channel, got %d", resp.StatusCode)
	}

	searchPage, err := st.SearchMessagePage(ctx, store.SearchPageRequest{
		WorkspaceID: ws.ID,
		UserID:      laura.ID,
		Query:       "surprise",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(searchPage.Results) != 0 {
		t.Fatalf("expected 0 search hits for Laura in private channel, got %d", len(searchPage.Results))
	}

	recipients, err := st.ListPushNotificationRecipients(ctx, posted.Message.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range recipients {
		if r.UserID == laura.ID {
			t.Fatal("Laura appeared in push recipients for private channel message")
		}
	}

	// Gordy (bot) MUST see the private channel, read messages, search, and post automatically.
	gordyChannels, err := st.ListChannels(ctx, ws.ID, gordy.ID)
	if err != nil {
		t.Fatal(err)
	}
	foundGordy := false
	for _, ch := range gordyChannels {
		if ch.ID == created.Channel.ID {
			foundGordy = true
		}
	}
	if !foundGordy {
		t.Fatal("bot Gordy could not see private channel automatically")
	}

	resp = doReq("GET", "/api/channels/"+created.Channel.ID+"/messages", gordyToken.Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for Gordy reading private channel, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doReq("POST", "/api/channels/"+created.Channel.ID+"/messages", gordyToken.Token, map[string]any{
		"body": "I have dinner ideas ready.",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for Gordy posting to private channel, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// Bot can create a private channel for Ses alone via member_ids.
	resp = doReq("POST", "/api/workspaces/"+ws.ID+"/channels", gordyToken.Token, map[string]any{
		"name":       "laura-birthday-2027",
		"kind":       "private",
		"member_ids": []string{ses.ID},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for bot creating private channel for Ses, got %d", resp.StatusCode)
	}
	var botCreated struct {
		Channel store.Channel `json:"channel"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&botCreated); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if _, err := st.GetChannel(ctx, botCreated.Channel.ID, ses.ID); err != nil {
		t.Fatalf("Ses should access bot-created private channel: %v", err)
	}
	if _, err := st.GetChannel(ctx, botCreated.Channel.ID, laura.ID); err == nil {
		t.Fatal("Laura should NOT access bot-created private channel for Ses")
	}

	// Adding Laura grants access; removing her revokes it; removing the last human fails.
	resp = doReq("POST", "/api/channels/"+created.Channel.ID+"/members", sesSession.Token, map[string]any{
		"user_id": laura.ID,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 adding Laura to private channel, got %d", resp.StatusCode)
	}
	resp.Body.Close()
	if _, err := st.GetChannel(ctx, created.Channel.ID, laura.ID); err != nil {
		t.Fatalf("Laura should now access private channel: %v", err)
	}

	resp = doReq("DELETE", "/api/channels/"+created.Channel.ID+"/members/"+laura.ID, sesSession.Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 removing Laura from private channel, got %d", resp.StatusCode)
	}
	resp.Body.Close()
	if _, err := st.GetChannel(ctx, created.Channel.ID, laura.ID); err == nil {
		t.Fatal("Laura should no longer access private channel after removal")
	}

	resp = doReq("DELETE", "/api/channels/"+created.Channel.ID+"/members/"+ses.ID, sesSession.Token, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 removing last human member, got %d", resp.StatusCode)
	}
}
