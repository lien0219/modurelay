//go:build unit

package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeTelegramSupportUsername(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "strips at sign and surrounding whitespace", input: "  @King_kkmomo  ", want: "King_kkmomo"},
		{name: "preserves valid username", input: "support_team7", want: "support_team7"},
		{name: "allows a digit as the first character", input: "123support", want: "123support"},
		{name: "allows maximum 32 characters", input: "a1234567890123456789012345678901", want: "a1234567890123456789012345678901"},
		{name: "uses default for blank username", input: "  ", want: "King_kkmomo"},
		{name: "rejects short usernames", input: "@abcd", wantErr: true},
		{name: "rejects URL input", input: "https://t.me/username", wantErr: true},
		{name: "rejects punctuation", input: "support.name", wantErr: true},
		{name: "allows underscore as the first character", input: "_supporter", want: "_supporter"},
		{name: "rejects repeated at signs", input: "@@supporter", wantErr: true},
		{name: "rejects usernames longer than 32 characters", input: "a12345678901234567890123456789012", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeTelegramSupportUsername(tt.input)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}
