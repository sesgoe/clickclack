package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openclaw/clickclack/apps/api/internal/realtime"
	"github.com/openclaw/clickclack/apps/api/internal/store"
	sqlitestore "github.com/openclaw/clickclack/apps/api/internal/store/sqlite"
)

// The smallest files each sniffed type needs: http.DetectContentType reads
// only the leading bytes.
var (
	testPNG  = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 32)...)
	testJPEG = append([]byte("\xff\xd8\xff\xe0"), bytes.Repeat([]byte{1}, 32)...)
)

func TestProfilePhotoUpload(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dataDir := t.TempDir()
	st, err := sqlitestore.Open("sqlite://" + filepath.Join(dataDir, "clickclack.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	owner, err := st.EnsureBootstrap(ctx, "Owner", "owner@example.com")
	if err != nil {
		t.Fatal(err)
	}
	second, err := st.CreateUser(ctx, store.CreateUserInput{DisplayName: "Second", Email: "second@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	avatarDir := filepath.Join(dataDir, "avatars")
	server := httptest.NewServer(New(st, realtime.NewHub(), Options{AvatarDir: avatarDir}).Handler())
	t.Cleanup(server.Close)
	photos := func() []string {
		t.Helper()
		names, err := filepath.Glob(filepath.Join(avatarDir, owner.ID+"-*"))
		if err != nil {
			t.Fatal(err)
		}
		return names
	}

	// An upload stores the photo and names its URL, and changes nothing else.
	status, first := postAvatar(t, server.URL, "", testPNG)
	if status != http.StatusCreated {
		t.Fatalf("upload: status %d", status)
	}
	if userID, _, ok := store.ParseUploadedAvatarURL(first); !ok || userID != owner.ID {
		t.Fatalf("upload answered %q", first)
	}
	me := getJSON[struct {
		User store.User `json:"user"`
	}](t, server.URL+"/api/me")
	if me.User.AvatarURL == first {
		t.Fatal("an upload alone must not change the profile")
	}

	// Saving that URL is an ordinary profile save, and anyone signed in can load it.
	saved := patchJSON[struct {
		User store.User `json:"user"`
	}](t, server.URL+"/api/me", map[string]string{"avatar_url": first})
	if saved.User.AvatarURL != first {
		t.Fatalf("saved avatar %q, want %q", saved.User.AvatarURL, first)
	}
	req, err := http.NewRequest(http.MethodGet, server.URL+first, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-ClickClack-User", second.ID)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !bytes.Equal(body, testPNG) {
		t.Fatalf("photo: status %d, %d bytes", resp.StatusCode, len(body))
	}
	if got := resp.Header.Get("Content-Type"); got != "image/png" {
		t.Fatalf("content type %q", got)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" || resp.Header.Get("Content-Security-Policy") != "sandbox" ||
		!strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("photo headers: %v", resp.Header)
	}

	// A second upload keeps the saved photo until the profile points elsewhere,
	// and a third drops the one that was never saved.
	_, second2 := postAvatar(t, server.URL, "", testJPEG)
	if second2 == first || len(photos()) != 2 {
		t.Fatalf("after a second upload: %q, files %v", second2, photos())
	}
	third := append(append([]byte(nil), testJPEG...), 2)
	_, third2 := postAvatar(t, server.URL, "", third)
	if names := photos(); len(names) != 2 {
		t.Fatalf("an unsaved photo was kept: %v", names)
	}
	expectStatus(t, http.MethodGet, server.URL+second2, nil, http.StatusNotFound)
	expectStatus(t, http.MethodGet, server.URL+first, nil, http.StatusOK)
	expectStatus(t, http.MethodGet, server.URL+third2, nil, http.StatusOK)

	// What isn't a picture is refused, by its bytes and not its name.
	for name, data := range map[string][]byte{
		"svg":   []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"html":  []byte("<!doctype html><script>alert(1)</script>"),
		"text":  []byte("not a picture"),
		"empty": {},
	} {
		if status, _ := postAvatar(t, server.URL, "", data); status != http.StatusBadRequest {
			t.Fatalf("%s upload: status %d", name, status)
		}
	}
	tooBig := append(append([]byte(nil), testPNG...), bytes.Repeat([]byte{0}, maxAvatarBytes)...)
	if status, _ := postAvatar(t, server.URL, "", tooBig); status != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized upload: status %d", status)
	}

	// Paths that name no stored photo, or try to leave the folder, find nothing.
	if err := os.WriteFile(filepath.Join(dataDir, "secret"), []byte("\x89PNG\r\n\x1a\nsecret"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"/api/users/" + owner.ID + "/avatar",
		"/api/users/" + owner.ID + "/avatar?v=000000000000",
		"/api/users/" + owner.ID + "/avatar?v=..%2F..%2Fsecret",
		"/api/users/" + second.ID + "/avatar?v=" + strings.TrimPrefix(first[strings.Index(first, "v="):], "v="),
		"/api/users/..%2Fsecret/avatar?v=000000000000",
	} {
		expectStatus(t, http.MethodGet, server.URL+path, nil, http.StatusNotFound)
	}

	// A bot's token can read a photo and cannot set one.
	workspaces := getJSON[struct {
		Workspaces []store.Workspace `json:"workspaces"`
	}](t, server.URL+"/api/workspaces")
	_, token, err := st.CreateBot(ctx, store.CreateBotInput{
		WorkspaceID: workspaces.Workspaces[0].ID,
		DisplayName: "Photo Bot",
		Handle:      "photo-bot",
		Scopes:      []string{"bot:write"},
		CreatedBy:   owner.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := postAvatar(t, server.URL, token.Token, testPNG); status != http.StatusForbidden {
		t.Fatalf("bot upload: status %d", status)
	}
	expectStatusWithBearer(t, token.Token, http.MethodGet, server.URL+first, nil, http.StatusOK)
}

func TestProfilePhotoUploadNeedsAFolder(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	st, err := sqlitestore.Open("sqlite://" + filepath.Join(t.TempDir(), "clickclack.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := st.EnsureBootstrap(ctx, "Owner", "owner@example.com"); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(st, realtime.NewHub(), Options{}).Handler())
	t.Cleanup(server.Close)
	if status, _ := postAvatar(t, server.URL, "", testPNG); status != http.StatusInternalServerError {
		t.Fatalf("upload without a folder: status %d", status)
	}
}

func TestUploadedAvatarURLIsAValidAvatar(t *testing.T) {
	t.Parallel()
	uploaded := store.UploadedAvatarURL("usr_01m7ybm05zawcwwpff405czp2s", "0123456789ab")
	if got, err := store.NormalizeAvatarURL(uploaded); err != nil || got != uploaded {
		t.Fatalf("NormalizeAvatarURL(%q) = %q, %v", uploaded, got, err)
	}
	for _, other := range []string{
		"/api/users/usr_1/avatar",
		"/api/users/usr_1/avatar?v=0123456789ab&x=1",
		"/api/uploads/upl_1",
		"//evil.example/api/users/usr_1/avatar?v=0123456789ab",
		"javascript:alert(1)",
	} {
		if _, err := store.NormalizeAvatarURL(other); err == nil {
			t.Fatalf("NormalizeAvatarURL(%q) was accepted", other)
		}
	}
}

// postAvatar uploads a photo as the dev-auth owner, or as a bot when token is
// set, and returns the status with the avatar_url the server named.
func postAvatar(t *testing.T, serverURL, token string, data []byte) (int, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "photo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, serverURL+"/api/me/avatar", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		AvatarURL string `json:"avatar_url"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out.AvatarURL
}
