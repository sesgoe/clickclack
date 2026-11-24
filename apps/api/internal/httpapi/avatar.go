package httpapi

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/openclaw/clickclack/apps/api/internal/store"
)

// maxAvatarBytes bounds a stored profile photo. The app scales a photo down
// before it uploads, so only another client ever comes near this.
const maxAvatarBytes = 1 << 20

// uploadMyAvatar stores a profile photo for the caller and answers with the
// URL to put in avatar_url. It does not change the profile: PATCH /api/me
// stays the one writer of avatar_url, so a photo that was uploaded and never
// saved changes nothing anyone sees.
//
// Photos live on local disk beside the database, one file per user and
// content hash. They are not message uploads: those are readable only by
// people who can see the message, and unattached ones are swept.
func (s *Server) uploadMyAvatar(w http.ResponseWriter, r *http.Request) {
	act, err := s.currentActor(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err)
		return
	}
	if act.botTokenID != "" {
		writeError(w, http.StatusForbidden, errors.New("bot tokens cannot update profiles"))
		return
	}
	if s.avatarDir == "" || !store.IsUserID(act.user.ID) {
		writeError(w, http.StatusInternalServerError, errors.New("profile photos are not configured"))
		return
	}
	// The multipart framing around the one file is well under a kilobyte.
	r.Body = http.MaxBytesReader(w, r.Body, maxAvatarBytes+4096)
	file, _, err := r.FormFile("file")
	if err != nil {
		writeUploadBodyError(w, err, http.StatusBadRequest)
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxAvatarBytes+1))
	if err != nil {
		writeUploadBodyError(w, err, http.StatusBadRequest)
		return
	}
	if len(data) > maxAvatarBytes {
		writeError(w, http.StatusRequestEntityTooLarge, errors.New("profile photo is larger than 1 MB"))
		return
	}
	if avatarContentType(data) == "" {
		writeError(w, http.StatusBadRequest, errors.New("profile photo must be a PNG, JPEG, GIF, or WebP image"))
		return
	}
	version := fmt.Sprintf("%x", sha256.Sum256(data))[:store.UploadedAvatarVersionLength]
	if err := s.saveAvatar(act.user.ID, version, data); err != nil {
		writeError(w, http.StatusInternalServerError, errors.New("could not store profile photo"))
		return
	}
	s.pruneAvatars(act.user.ID, version, act.user.AvatarURL)
	writeJSON(w, http.StatusCreated, map[string]any{"avatar_url": store.UploadedAvatarURL(act.user.ID, version)})
}

func (s *Server) saveAvatar(userID, version string, data []byte) error {
	if err := os.MkdirAll(s.avatarDir, 0o750); err != nil {
		return err
	}
	// Written beside the final name and renamed, so a reader never sees half a photo.
	temp, err := os.CreateTemp(s.avatarDir, ".upload-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), s.avatarPath(userID, version))
}

// pruneAvatars drops the caller's older photos, keeping the new one and the
// one their profile still points at, which stays in use until they save.
func (s *Server) pruneAvatars(userID, keepVersion, currentAvatarURL string) {
	matches, err := filepath.Glob(filepath.Join(s.avatarDir, userID+"-*"))
	if err != nil {
		return
	}
	keep := map[string]bool{s.avatarPath(userID, keepVersion): true}
	if owner, version, ok := store.ParseUploadedAvatarURL(currentAvatarURL); ok && owner == userID {
		keep[s.avatarPath(userID, version)] = true
	}
	for _, match := range matches {
		if !keep[match] {
			_ = os.Remove(match)
		}
	}
}

func (s *Server) avatarPath(userID, version string) string {
	return filepath.Join(s.avatarDir, userID+"-"+version)
}

// getUserAvatar serves an uploaded profile photo to anyone signed in. The
// version in the URL is the photo's content hash, so a response can be cached
// for good: a new photo has a new URL.
func (s *Server) getUserAvatar(w http.ResponseWriter, r *http.Request) {
	if _, err := s.currentActor(r); err != nil {
		writeError(w, http.StatusUnauthorized, err)
		return
	}
	userID := chi.URLParam(r, "user_id")
	version := r.URL.Query().Get("v")
	if s.avatarDir == "" || !store.IsUserID(userID) || !store.IsUploadedAvatarVersion(version) {
		writeError(w, http.StatusNotFound, errors.New("profile photo not found"))
		return
	}
	file, err := os.Open(s.avatarPath(userID, version))
	if err != nil {
		writeError(w, http.StatusNotFound, errors.New("profile photo not found"))
		return
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		writeError(w, http.StatusNotFound, errors.New("profile photo not found"))
		return
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	contentType := avatarContentType(head[:n])
	if contentType == "" {
		writeError(w, http.StatusNotFound, errors.New("profile photo not found"))
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		writeError(w, http.StatusInternalServerError, errors.New("could not read profile photo"))
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeContent(w, r, "", info.ModTime(), file)
}

// avatarContentType names the image type the bytes start with, or "" for
// anything a browser should not be handed as a picture. It reads the bytes
// themselves, never a client's claim, and leaves out SVG, which can script.
func avatarContentType(data []byte) string {
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(data), ";")[0]))
	switch contentType {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return contentType
	default:
		return ""
	}
}
