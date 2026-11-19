package service

import (
	"fmt"
	"regexp"
	"strings"
)

const DefaultTelegramSupportUsername = "King_kkmomo"

var telegramSupportUsernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{5,32}$`)

// NormalizeTelegramSupportUsername trims whitespace and one optional @ prefix.
// Telegram usernames are limited to 5-32 ASCII letters, digits, or underscores.
// An empty value restores the default.
func NormalizeTelegramSupportUsername(username string) (string, error) {
	username = strings.TrimSpace(username)
	username = strings.TrimPrefix(username, "@")
	if username == "" {
		return DefaultTelegramSupportUsername, nil
	}
	if !telegramSupportUsernamePattern.MatchString(username) {
		return "", fmt.Errorf("Telegram username must be 5-32 characters using only letters, digits, or underscores")
	}
	return username, nil
}

func telegramSupportUsernameOrDefault(username string) string {
	normalized, err := NormalizeTelegramSupportUsername(username)
	if err != nil {
		return DefaultTelegramSupportUsername
	}
	return normalized
}
