package edge

import (
	"net/http"
	"path"
	"strings"
	"sync"
	"time"
)

// Restrict optional discovery surfaces independently of Nextcloud's share policy.
// Allow DAV clients to discover their file root without publishing principals.
func FilesPolicy(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.ToLower(r.URL.Path)
		p = strings.TrimSuffix(p, "/")
		if p == "" {
			p = "/"
		}
		if path.Clean(p) != p || strings.ContainsAny(p, "\\\x00") || strings.Contains(strings.ToLower(r.URL.EscapedPath()), "%2f") {
			http.Error(w, "Invalid path", 400)
			return
		}
		p = strings.TrimPrefix(p, "/index.php")
		blocked := false
		for _, prefix := range []string{"/avatar/", "/u/", "/profile/", "/remote.php/carddav/", "/remote.php/caldav/", "/public.php/", "/ocs/v1.php/cloud/users/", "/ocs/v2.php/cloud/users/", "/ocs/v1.php/cloud/groups/", "/ocs/v2.php/cloud/groups/"} {
			if strings.HasPrefix(p+"/", prefix) {
				blocked = true
			}
		}
		if strings.HasPrefix(p, "/remote.php/dav/") {
			area, _, _ := strings.Cut(strings.TrimPrefix(p, "/remote.php/dav/"), "/")
			switch area {
			case "files", "uploads", "trashbin", "versions":
			default:
				blocked = true
			}
		}
		if p == "/remote.php/dav" && (r.Method == "REPORT" || r.Method == "SEARCH" || r.Header.Get("Depth") != "0" && r.Method == "PROPFIND") {
			blocked = true
		}
		if blocked {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func PublicMedia(r *http.Request) bool {
	p := strings.ToLower(r.URL.Path)
	if path.Clean(p) != strings.TrimSuffix(p, "/") && p != "/" {
		return false
	}
	if r.Method == http.MethodOptions {
		return true
	}
	switch p {
	case "/", "/__mdservice/connect", "/system/info/public", "/system/ping", "/quickconnect/enabled", "/quickconnect/initiate", "/quickconnect/connect", "/users/authenticatewithquickconnect":
		return true
	}
	return strings.HasPrefix(p, "/web/") || strings.HasPrefix(p, "/sso/oidc/")
}

type lease struct {
	count int
	until time.Time
}

// HLS segments belonging to one credential, item and play session share a
// lease. Direct streams hold their slot for the lifetime of the response.
func LimitStreams(next http.Handler, limit int) http.Handler {
	var mu sync.Mutex
	active := make(map[string]lease)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.SplitN(strings.TrimPrefix(strings.ToLower(r.URL.Path), "/"), "/", 3)
		if r.Method != "GET" || len(parts) != 3 || (parts[0] != "audio" && parts[0] != "videos" && parts[0] != "items") {
			next.ServeHTTP(w, r)
			return
		}
		route := parts[2]
		hls := strings.HasPrefix(route, "hls") || strings.HasSuffix(route, ".m3u8") || strings.HasSuffix(route, ".ts") || strings.HasSuffix(route, ".m4s")
		if !hls && !strings.HasPrefix(route, "stream") && route != "download" && !strings.HasPrefix(route, "universal") {
			next.ServeHTTP(w, r)
			return
		}
		key := randomID()
		if hls {
			token, _ := requestToken(r)
			for k, values := range r.URL.Query() {
				if strings.EqualFold(k, "PlaySessionId") && values[0] != "" {
					key = token + "/" + parts[1] + "/" + values[0]
				}
			}
			if !strings.Contains(key, "/") {
				key = token + "/" + parts[1]
			}
		}
		mu.Lock()
		for id, l := range active {
			if l.count == 0 && time.Now().After(l.until) {
				delete(active, id)
			}
		}
		l, ok := active[key]
		if !ok && len(active) >= limit {
			mu.Unlock()
			w.Header().Set("Retry-After", "10")
			http.Error(w, "Household streaming limit reached", 429)
			return
		}
		l.count++
		active[key] = l
		mu.Unlock()
		defer func() {
			mu.Lock()
			defer mu.Unlock()
			l := active[key]
			l.count--
			if !hls {
				delete(active, key)
				return
			}
			l.until = time.Now().Add(15 * time.Second)
			active[key] = l
		}()
		next.ServeHTTP(w, r)
	})
}
