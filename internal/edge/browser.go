package edge

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	portalCookie = "__Host-mdportal"
	mediaCookie  = "__Host-mdmedia"
	returnCookie = "__Host-mdmedia-return"
	portalHeader = "X-MDMedia-Connect-User"
)

var ErrUnauthorized = errors.New("media session is not authorized")

type browserSession struct {
	user            string
	mediaID         string
	origin, cookies string
}

type ticket struct {
	portal  string
	expires time.Time
}

type credential struct {
	pairing
	portal string
}

// BrowserBindings matches media credentials to their authenticated portal
// browser. Only the Jellyfin token issue responses can introduce credentials.
type BrowserBindings struct {
	mu           sync.Mutex
	state        string
	unhealthy    bool
	checkSession func(context.Context, browserSession) error
	tickets      map[string]ticket
	browsers     map[string]browserSession
	credentials  map[[32]byte]credential
}

func NewBrowserBindings() *BrowserBindings {
	return &BrowserBindings{
		tickets:     make(map[string]ticket),
		browsers:    make(map[string]browserSession),
		credentials: make(map[[32]byte]credential),
	}
}

func randomID() string {
	var raw [24]byte
	_, _ = rand.Read(raw[:])
	return hex.EncodeToString(raw[:])
}

func cookieValue(r *http.Request, name string) string {
	cookie, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func browserCookie(name, value string, age int) *http.Cookie {
	return &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: age,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	}
}

func topLevel(r *http.Request) bool {
	return r.Method == http.MethodGet &&
		r.Header.Get("Sec-Fetch-Mode") == "navigate" &&
		r.Header.Get("Sec-Fetch-Dest") == "document"
}

func (b *BrowserBindings) BindPortal(proxy *httputil.ReverseProxy, origins map[string]bool) {
	modify := proxy.ModifyResponse
	proxy.ModifyResponse = func(response *http.Response) error {
		if err := modify(response); err != nil {
			return err
		}
		request := response.Request
		mediaOrigin := strings.TrimSuffix(response.Header.Get("Location"), "/__mdservice/connect")
		user := response.Header.Get(portalHeader)
		response.Header.Del(portalHeader)
		portal := cookieValue(request, portalCookie)

		b.mu.Lock()
		defer b.mu.Unlock()
		if (request.URL.Path == "/index.php/logout" || request.URL.Path == "/logout") &&
			redirected(response) && response.Header.Get("X-User-Id") != "" {
			if session, exists := b.browsers[portal]; exists && session.user == response.Header.Get("X-User-Id") {
				b.remove(portal)
				response.Header.Add("Set-Cookie", browserCookie(portalCookie, "", -1).String())
			}
			return nil
		}

		if (request.URL.Path != "/index.php/apps/mdmedia/connect" && request.URL.Path != "/apps/mdmedia/connect") ||
			!origins[mediaOrigin] || user == "" || !topLevel(request) || !redirected(response) ||
			response.Header.Get("Location") != mediaOrigin+"/__mdservice/connect" {
			return nil
		}
		now := time.Now()
		for id, existing := range b.tickets {
			if existing.expires.Before(now) {
				delete(b.tickets, id)
			}
		}
		if len(b.tickets) >= 512 {
			return errors.New("browser admission capacity exceeded")
		}
		proof := &http.Request{Header: make(http.Header)}
		for _, c := range request.Cookies() {
			switch c.Name {
			case portalCookie, "nc_token", "nc_session_id", "nc_username":
				continue
			}
			proof.AddCookie(c)
		}
		cookies := proof.Header.Get("Cookie")
		session, exists := b.browsers[portal]
		if !exists || session.user != user || session.origin != mediaOrigin || session.cookies != cookies {
			b.remove(portal)
			portal = randomID()
			b.browsers[portal] = browserSession{user: user, origin: mediaOrigin, cookies: cookies}
		}
		admission := randomID()
		b.tickets[admission] = ticket{portal: portal, expires: now.Add(time.Minute)}
		response.Header.Add("Set-Cookie", browserCookie(portalCookie, portal, 0).String())
		response.Header.Set("Location", mediaOrigin+"/__mdservice/connect?ticket="+url.QueryEscape(admission))
		response.Header.Set("Cache-Control", "no-store")
		return nil
	}
}

func redirected(response *http.Response) bool {
	return response.StatusCode == http.StatusSeeOther ||
		response.StatusCode == http.StatusFound ||
		response.StatusCode == http.StatusTemporaryRedirect
}

// remove is called with the registry locked.
func (b *BrowserBindings) remove(portal string) {
	if portal == "" {
		return
	}
	delete(b.browsers, portal)
	for hash, grant := range b.credentials {
		if grant.portal == portal {
			delete(b.credentials, hash)
		}
	}
}

func (b *BrowserBindings) BindMedia(proxy *httputil.ReverseProxy, allowLabOperator bool, returnTo, origin string) http.Handler {
	modify := proxy.ModifyResponse
	rewrite := proxy.Rewrite
	proxy.Rewrite = func(request *httputil.ProxyRequest) {
		rewrite(request)
		if _, issue := tokenIssue(request.Out, allowLabOperator); issue {
			request.Out.Header.Set("Accept-Encoding", "identity")
		}
	}
	proxy.ModifyResponse = func(response *http.Response) error {
		if err := modify(response); err != nil {
			return err
		}
		browser, issue := tokenIssue(response.Request, allowLabOperator)
		if !issue || response.StatusCode != http.StatusOK {
			return nil
		}
		defer response.Body.Close()
		const max = 1 << 20
		data, err := io.ReadAll(io.LimitReader(response.Body, max+1))
		if err != nil || len(data) > max {
			return errors.New("invalid token issue response")
		}
		var issued struct {
			AccessToken string
			User        struct{ Name string }
			SessionInfo struct{ DeviceName string }
		}
		if err := json.Unmarshal(data, &issued); err != nil || issued.AccessToken == "" || issued.User.Name == "" {
			return errors.New("invalid token issue response")
		}

		b.mu.Lock()
		defer b.mu.Unlock()
		if b.unhealthy {
			return ErrUnauthorized
		}
		grant := credential{pairing: pairing{User: issued.User.Name, Origin: origin}}
		if !browser {
			name := issued.SessionInfo.DeviceName
			if name == "" || len(name) > 128 {
				name = "Paired device"
			}
			grant.Device = device{ID: randomID(), Name: name}
		}
		if browser {
			mediaID := cookieValue(response.Request, mediaCookie)
			for portal, session := range b.browsers {
				if mediaID != "" && session.origin == origin && session.mediaID == mediaID && session.user == issued.User.Name {
					grant.portal = portal
					break
				}
			}
			if grant.portal == "" {
				return ErrUnauthorized
			}
		}
		key := sha256.Sum256([]byte(issued.AccessToken))
		b.credentials[key] = grant
		if !browser && !allowLabOperator {
			if err := b.save(); err != nil {
				delete(b.credentials, key)
				return err
			}
		}
		response.Body = io.NopCloser(bytes.NewReader(data))
		response.Header.Set("Cache-Control", "no-store")
		return nil
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/__mdservice/connect" {
			if !topLevel(r) {
				http.Error(w, "Open Media in a browser tab", http.StatusBadRequest)
				return
			}
			admission := r.URL.Query().Get("ticket")
			b.mu.Lock()
			entry, exists := b.tickets[admission]
			delete(b.tickets, admission)
			session, attached := b.browsers[entry.portal]
			if !exists || !attached || session.origin != origin || time.Now().After(entry.expires) {
				b.mu.Unlock()
				http.Error(w, "Connect Media through Files", http.StatusUnauthorized)
				return
			}
			if session.mediaID == "" {
				session.mediaID = randomID()
				b.browsers[entry.portal] = session
			}
			b.mu.Unlock()
			w.Header().Set("Cache-Control", "no-store")
			http.SetCookie(w, browserCookie(mediaCookie, session.mediaID, 0))
			http.SetCookie(w, browserCookie(returnCookie, "1", 300))
			http.Redirect(w, r, "/sso/OIDC/Start/morandata", http.StatusSeeOther)
			return
		}
		if topLevel(r) && r.URL.Path == "/" && cookieValue(r, returnCookie) == "1" {
			w.Header().Set("Cache-Control", "no-store")
			http.SetCookie(w, browserCookie(returnCookie, "", -1))
			http.Redirect(w, r, returnTo, http.StatusSeeOther)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

func tokenIssue(request *http.Request, allowLabOperator bool) (browser, issue bool) {
	if request.Method != http.MethodPost {
		return false, false
	}
	switch strings.ToLower(request.URL.Path) {
	case "/sso/oidc/auth/morandata":
		return true, true
	case "/users/authenticatewithquickconnect":
		return false, true
	case "/users/authenticatebyname":
		return false, allowLabOperator
	default:
		return false, false
	}
}

func (b *BrowserBindings) Authorize(ctx context.Context, r *http.Request) error {
	_, err := b.Identity(ctx, r)
	return err
}

func requestToken(r *http.Request) (string, error) {
	var token string
	present := func(value string) bool {
		value = strings.TrimSpace(value)
		if value == "" {
			return true
		}
		if token != "" && token != value {
			return false
		}
		token = value
		return true
	}
	for _, header := range []string{"Authorization", "X-Emby-Authorization"} {
		for _, value := range r.Header.Values(header) {
			found, err := mediaBrowserToken(value)
			if err != nil || !present(found) {
				return "", ErrUnauthorized
			}
		}
	}
	for _, header := range []string{"X-Emby-Token", "X-MediaBrowser-Token"} {
		for _, value := range r.Header.Values(header) {
			if !present(value) {
				return "", ErrUnauthorized
			}
		}
	}
	for key, values := range r.URL.Query() {
		if strings.EqualFold(key, "api_key") || strings.EqualFold(key, "apikey") {
			for _, value := range values {
				if !present(value) {
					return "", ErrUnauthorized
				}
			}
		}
	}
	return token, nil
}

func (b *BrowserBindings) Identity(ctx context.Context, r *http.Request) (string, error) {
	token, err := requestToken(r)
	if err != nil || token == "" {
		return "", err
	}
	b.mu.Lock()
	grant, exists := b.credentials[sha256.Sum256([]byte(token))]
	session, attached := b.browsers[grant.portal]
	unhealthy := b.unhealthy
	b.mu.Unlock()
	if unhealthy || !exists || (grant.Origin != "" && grant.Origin != "https://"+r.Host) {
		return "", ErrUnauthorized
	}
	if grant.portal != "" {
		if !attached || cookieValue(r, mediaCookie) != session.mediaID {
			return "", ErrUnauthorized
		}
		if err := b.liveSession(ctx, session); err != nil {
			return "", err
		}
	}
	return grant.User, nil
}

func mediaBrowserToken(value string) (string, error) {
	scheme, fields, found := strings.Cut(value, " ")
	if !found || (!strings.EqualFold(scheme, "MediaBrowser") && !strings.EqualFold(scheme, "Emby")) {
		return "", nil
	}
	var token string
	for fields != "" {
		quoted := false
		end := len(fields)
		for index, character := range fields {
			if character == '"' {
				quoted = !quoted
			} else if character == ',' && !quoted {
				end = index
				break
			}
		}
		if quoted {
			return "", ErrUnauthorized
		}
		key, raw, ok := strings.Cut(fields[:end], "=")
		fields = strings.TrimPrefix(fields[end:], ",")
		if !ok {
			return "", ErrUnauthorized
		}
		if strings.EqualFold(strings.TrimSpace(key), "Token") {
			if token != "" {
				return "", ErrUnauthorized
			}
			decoded, err := url.QueryUnescape(strings.Trim(strings.TrimSpace(raw), `"`))
			if err != nil || decoded == "" {
				return "", ErrUnauthorized
			}
			token = decoded
		}
	}
	return token, nil
}
