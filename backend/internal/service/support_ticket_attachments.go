package service

import (
	"bytes"
	_ "golang.org/x/image/webp"
	"image"
	"mime"
	"path"
	"strings"
	"unicode"
)

const (
	SupportTicketMaxAttachments         = 2
	SupportTicketAttachmentMaxBytes     = 2 << 20
	SupportTicketAttachmentMaxPixels    = int64(12_000_000)
	SupportTicketAttachmentMaxDimension = 8192
)

func ValidateSupportTicketAttachment(fileName, declaredContentType string, content []byte) (SupportTicketAttachmentInput, error) {
	if len(content) == 0 || len(content) > SupportTicketAttachmentMaxBytes {
		return SupportTicketAttachmentInput{}, ErrSupportTicketInvalid
	}
	contentType, _, err := mime.ParseMediaType(strings.TrimSpace(declaredContentType))
	if err != nil {
		return SupportTicketAttachmentInput{}, ErrSupportTicketInvalid
	}

	actualType, expectedFormat, ok := supportTicketImageType(content)
	if !ok || contentType != actualType {
		return SupportTicketAttachmentInput{}, ErrSupportTicketInvalid
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil || format != expectedFormat || !validSupportTicketImageDimensions(config.Width, config.Height) {
		return SupportTicketAttachmentInput{}, ErrSupportTicketInvalid
	}
	decoded, format, err := image.Decode(bytes.NewReader(content))
	if err != nil || format != expectedFormat || decoded.Bounds().Dx() != config.Width || decoded.Bounds().Dy() != config.Height {
		return SupportTicketAttachmentInput{}, ErrSupportTicketInvalid
	}

	name := strings.ReplaceAll(strings.TrimSpace(fileName), "\\", "/")
	name = path.Base(name)
	if name == "." || name == "/" || name == "" {
		name = "attachment" + supportTicketImageExtension(actualType)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return SupportTicketAttachmentInput{}, ErrSupportTicketInvalid
		}
	}
	if len([]byte(name)) > 255 {
		return SupportTicketAttachmentInput{}, ErrSupportTicketInvalid
	}
	return SupportTicketAttachmentInput{FileName: name, ContentType: actualType, Content: content}, nil
}

func supportTicketImageType(content []byte) (contentType, format string, ok bool) {
	switch {
	case len(content) >= 3 && content[0] == 0xff && content[1] == 0xd8 && content[2] == 0xff:
		return "image/jpeg", "jpeg", true
	case len(content) >= 8 && bytes.Equal(content[:8], []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}):
		return "image/png", "png", true
	case len(content) >= 12 && string(content[:4]) == "RIFF" && string(content[8:12]) == "WEBP":
		return "image/webp", "webp", true
	default:
		return "", "", false
	}
}

func supportTicketImageExtension(contentType string) string {
	switch contentType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	default:
		return ""
	}
}

func validSupportTicketImageDimensions(width, height int) bool {
	if width <= 0 || height <= 0 || width > SupportTicketAttachmentMaxDimension || height > SupportTicketAttachmentMaxDimension {
		return false
	}
	return int64(width)*int64(height) <= SupportTicketAttachmentMaxPixels
}
