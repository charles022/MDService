package edge

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// Proxy owns forwarded identity and permits framing only for the Jellyfin web document.
func Proxy(target *url.URL, frameOrigin string) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		FlushInterval: -1,
		Rewrite: func(request *httputil.ProxyRequest) {
			request.SetURL(target)
			request.SetXForwarded()
			request.Out.Host = request.In.Host
			for _, header := range []string{"X-Real-IP", "X-Forwarded-Port", "X-Forwarded-Prefix", "X-Original-URL", "X-Rewrite-URL"} {
				request.Out.Header.Del(header)
			}
		},
		ModifyResponse: func(response *http.Response) error {
			path := strings.ToLower(response.Request.URL.Path)
			if frameOrigin != "" && response.StatusCode == http.StatusOK &&
				(path == "/web/" || path == "/web/index.html") &&
				strings.HasPrefix(response.Header.Get("Content-Type"), "text/html") {
				response.Header.Del("X-Frame-Options")
				response.Header.Add("Content-Security-Policy", "frame-ancestors "+frameOrigin)
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "Upstream unavailable", http.StatusBadGateway)
		},
	}
}
