package edge

import (
	"net/http"
	"path"
	"regexp"
	"strings"
)

var guid = regexp.MustCompile(`^(?:[a-f0-9]{32}|[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12})$`)

// ContentID identifies the file behind a Jellyfin resource. In particular,
// knowing an item ID must never be sufficient to retrieve the stream. Use
// Jellyfin's ordinary permissions as well as the verified projection.
func ContentID(r *http.Request) (string, error) {
	p := strings.ToLower(strings.TrimSuffix(r.URL.Path, "/"))
	if p == "" {
		return "", nil
	}
	if path.Clean(p) != p || strings.ContainsAny(p, "\\\x00") || strings.Contains(strings.ToLower(r.URL.EscapedPath()), "%2f") {
		return "", ErrUnauthorized
	}
	parts := strings.Split(p[1:], "/")
	switch parts[0] {
	case "livetv", "livestreams", "channels", "plugins", "startup":
		return "", ErrUnauthorized
	case "videos", "audio", "mediasegments", "items", "useritems":
	default:
		return "", nil
	}
	if len(parts) < 2 {
		return "", nil
	}
	if parts[0] == "items" || parts[0] == "useritems" {
		switch parts[1] {
		case "counts", "filters", "filters2", "latest", "root", "suggestions", "resume":
			return "", nil
		}
	}
	if !guid.MatchString(parts[1]) {
		return "", ErrUnauthorized
	}
	id := strings.ReplaceAll(parts[1], "-", "")
	if len(parts) > 3 && (parts[3] == "subtitles" || parts[3] == "attachments") && strings.ReplaceAll(parts[2], "-", "") != id {
		return "", ErrUnauthorized
	}
	for key, values := range r.URL.Query() {
		switch strings.ToLower(key) {
		case "mediasourceid", "itemid":
			for _, value := range values {
				if value != "" && strings.ReplaceAll(strings.ToLower(value), "-", "") != id {
					return "", ErrUnauthorized
				}
			}
		case "livestreamid":
			return "", ErrUnauthorized
		}
	}
	return id, nil
}
