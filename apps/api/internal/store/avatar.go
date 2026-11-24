package store

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
)

func ResolveAvatarURL(avatarURL, email string) string {
	if explicit := strings.TrimSpace(avatarURL); explicit != "" {
		return explicit
	}
	normalizedEmail := strings.ToLower(strings.TrimSpace(email))
	if normalizedEmail == "" {
		return ""
	}
	hash := sha256.Sum256([]byte(normalizedEmail))
	return fmt.Sprintf("https://gravatar.com/avatar/%x?d=identicon", hash)
}

// An uploaded profile photo is served by the API itself, so its avatar_url is
// a path on this server rather than an http(s) URL: the user it belongs to and
// the photo's content hash, which makes each photo's URL permanent.
const UploadedAvatarVersionLength = 12

var (
	userIDPattern         = regexp.MustCompile(`^usr_[0-9a-z]{1,64}$`)
	uploadedAvatarPattern = regexp.MustCompile(`^/api/users/(usr_[0-9a-z]{1,64})/avatar\?v=([0-9a-f]{12})$`)
	uploadedAvatarVersion = regexp.MustCompile(`^[0-9a-f]{12}$`)
)

// IsUserID reports whether a value has the shape of a user id, which makes it
// safe to use as part of a file name.
func IsUserID(value string) bool {
	return userIDPattern.MatchString(value)
}

func IsUploadedAvatarVersion(value string) bool {
	return uploadedAvatarVersion.MatchString(value)
}

func UploadedAvatarURL(userID, version string) string {
	return fmt.Sprintf("/api/users/%s/avatar?v=%s", userID, version)
}

// ParseUploadedAvatarURL splits an uploaded photo's avatar_url into its user
// and version. ok is false for any other URL.
func ParseUploadedAvatarURL(avatarURL string) (userID, version string, ok bool) {
	match := uploadedAvatarPattern.FindStringSubmatch(avatarURL)
	if match == nil {
		return "", "", false
	}
	return match[1], match[2], true
}
