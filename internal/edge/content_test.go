package edge

import (
	"net/http/httptest"
	"testing"
)

func TestItemBinding(t *testing.T) {
	id := randomID()[:32]
	for _, path := range []string{"/Videos/" + id + "/master.m3u8", "/Audio/" + id + "/stream.mp3", "/Items/" + id + "/Download", "/UserItems/" + id + "/UserData", "/Items/" + id + "/Images/Primary", "/Videos/" + id + "/" + id + "/Subtitles/0/Stream.vtt"} {
		if item, err := ContentID(httptest.NewRequest("GET", path, nil)); err != nil || item != id {
			t.Fatal("missing content binding")
		}
	}
	for _, path := range []string{"/Videos/" + id + "/stream?MediaSourceId=" + randomID()[:32], "/Audio/unknown/stream", "/Videos/" + id + "/" + randomID()[:32] + "/Subtitles/0/Stream.vtt"} {
		if _, err := ContentID(httptest.NewRequest("GET", path, nil)); err == nil {
			t.Fatal("ambiguous content allowed")
		}
	}
}
