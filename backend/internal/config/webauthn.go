package config

import (
	"errors"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
)

var webAuthnRelatedOriginDomain = idna.New(idna.MapForLookup(), idna.VerifyDNSLength(true))

// AllowedOrigins returns the explicit origin allowlist used for both registration and login.
func (c WebAuthnConfig) AllowedOrigins() []string {
	origins := make([]string, 0, len(c.RPOrigins)+len(c.RelatedOrigins))
	origins = append(origins, c.RPOrigins...)
	return append(origins, c.RelatedOrigins...)
}

// normalizeWebAuthnRelatedOrigin validates the operator's explicit Origin allowlist.
// The browser independently checks the RP ID's /.well-known/webauthn declaration.
func normalizeWebAuthnRelatedOrigin(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" {
		return "", errors.New("must be an absolute HTTPS origin")
	}
	if u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || strings.Contains(raw, "#") {
		return "", errors.New("must not include userinfo, path, query, or fragment")
	}

	host, err := webAuthnRelatedOriginDomain.ToASCII(u.Hostname())
	if err != nil || strings.ContainsAny(u.Host, "[]*") {
		return "", errors.New("must have a valid domain without wildcards")
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return "", errors.New("must use a domain, not an IP address")
	}
	if _, err := publicsuffix.EffectiveTLDPlusOne(host); err != nil {
		return "", errors.New("must have a registrable domain")
	}
	if strings.HasSuffix(u.Host, ":") {
		return "", errors.New("must have a valid port")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return "", errors.New("must have a valid port")
		}
		if n != 443 {
			host += ":" + strconv.Itoa(n)
		}
	}
	return "https://" + host, nil
}
