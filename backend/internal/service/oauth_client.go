package service

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const (
	maxRedirectURIs      = 5
	maxRedirectURILength = 512

	claudeRedirectURI  = "https://claude.ai/api/mcp/auth_callback"
	chatGPTRedirectURI = "https://chatgpt.com/connector_platform_oauth_redirect"
	// googleRedirectHost serves every Google developer, so its addresses are never trusted as a
	// group: an owner has to list the exact one.
	googleRedirectHost = "oauth-redirect.googleusercontent.com"
)

// chatGPTConnectorRedirect matches the address ChatGPT makes for a single connector.
var chatGPTConnectorRedirect = regexp.MustCompile(`^https://chatgpt\.com/connector/oauth/[A-Za-z0-9_-]{1,128}$`)

// oauthClient is a registered assistant. All of it is inside the client ID, which is signed, so
// registering, which anyone may do, stores nothing.
type oauthClient struct {
	Name         string   `json:"n,omitempty"`
	RedirectURIs []string `json:"r"`
	// Nonce gives every registration its own ID.
	Nonce []byte `json:"x"`
}

// oauthClients makes and checks client IDs.
type oauthClients struct {
	key []byte
	// extraRedirectURIs are allowed besides the known assistants and local apps.
	extraRedirectURIs []string
}

func newOAuthClients(secret string, extraRedirectURIs []string) *oauthClients {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("mcp oauth client id v1"))
	return &oauthClients{key: mac.Sum(nil), extraRedirectURIs: extraRedirectURIs}
}

var errUnknownOAuthClient = errors.New("unknown client_id")

// register returns the ID for an assistant, or ErrOAuthRedirectNotAllowed.
func (c *oauthClients) register(name string, redirectURIs []string) (string, error) {
	if len(redirectURIs) == 0 || len(redirectURIs) > maxRedirectURIs {
		return "", ErrOAuthRedirectNotAllowed
	}
	for _, uri := range redirectURIs {
		if !c.isAllowed(uri) {
			return "", ErrOAuthRedirectNotAllowed
		}
	}
	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("register oauth client: %w", err)
	}
	payload, err := json.Marshal(oauthClient{Name: cleanClientName(name), RedirectURIs: redirectURIs, Nonce: nonce})
	if err != nil {
		return "", fmt.Errorf("register oauth client: %w", err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	return encoded + "." + base64.RawURLEncoding.EncodeToString(c.sign(encoded)), nil
}

func (c *oauthClients) parse(clientID string) (*oauthClient, error) {
	encoded, signature, _ := strings.Cut(clientID, ".")
	given, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil || !hmac.Equal(given, c.sign(encoded)) {
		return nil, errUnknownOAuthClient
	}
	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errUnknownOAuthClient
	}
	var client oauthClient
	if err := json.Unmarshal(payload, &client); err != nil {
		return nil, errUnknownOAuthClient
	}
	return &client, nil
}

func (c *oauthClients) sign(encoded string) []byte {
	mac := hmac.New(sha256.New, c.key)
	mac.Write([]byte(encoded))
	return mac.Sum(nil)
}

// isAllowed decides where codes may be sent. An address someone else controls would let them
// read the data of anyone who taps Allow.
func (c *oauthClients) isAllowed(uri string) bool {
	if len(uri) > maxRedirectURILength {
		return false
	}
	return uri == claudeRedirectURI ||
		uri == chatGPTRedirectURI ||
		chatGPTConnectorRedirect.MatchString(uri) ||
		isLoopbackRedirect(uri) ||
		slices.Contains(c.extraRedirectURIs, uri)
}

// accepts reports whether the assistant registered this address, which must also still be allowed.
func (c *oauthClients) accepts(client *oauthClient, uri string) bool {
	return c.isAllowed(uri) && slices.ContainsFunc(client.RedirectURIs, func(registered string) bool {
		return registered == uri || sameLoopbackRedirect(registered, uri)
	})
}

// displayName goes by the address the code is sent to, because an assistant can register under
// any name. Only a local app has to be taken at its word.
func (client *oauthClient) displayName(redirectURI string) string {
	switch {
	case isLoopbackRedirect(redirectURI):
		if client.Name != "" {
			return client.Name
		}
		return "Local app"
	case redirectURI == claudeRedirectURI:
		return "Claude"
	case redirectURI == chatGPTRedirectURI, chatGPTConnectorRedirect.MatchString(redirectURI):
		return "ChatGPT"
	case isGoogleRedirect(redirectURI):
		return "Gemini"
	}
	u, err := url.Parse(redirectURI)
	if err != nil {
		return "Assistant"
	}
	return cleanClientName(u.Host)
}

// keepsRefreshToken is true for Google, which asks servers to return the same refresh token.
func (client *oauthClient) keepsRefreshToken() bool {
	return slices.ContainsFunc(client.RedirectURIs, isGoogleRedirect)
}

func isGoogleRedirect(uri string) bool {
	return strings.HasPrefix(uri, "https://"+googleRedirectHost+"/")
}

// isLoopbackRedirect accepts addresses that only reach the computer the browser runs on.
func isLoopbackRedirect(uri string) bool {
	_, ok := parseLoopback(uri)
	return ok
}

// sameLoopbackRedirect ignores the port, which local apps choose each time they start.
func sameLoopbackRedirect(a, b string) bool {
	first, ok := parseLoopback(a)
	if !ok {
		return false
	}
	second, ok := parseLoopback(b)
	return ok && first.Hostname() == second.Hostname() && first.EscapedPath() == second.EscapedPath()
}

func parseLoopback(uri string) (*url.URL, bool) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || strings.Contains(uri, "#") {
		return nil, false
	}
	host := u.Hostname()
	if host != "localhost" && host != net.IPv4(127, 0, 0, 1).String() && host != net.IPv6loopback.String() {
		return nil, false
	}
	return u, true
}

func cleanClientName(name string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, name))
	if runes := []rune(name); len(runes) > maxAPITokenNameRunes {
		name = string(runes[:maxAPITokenNameRunes])
	}
	return name
}
