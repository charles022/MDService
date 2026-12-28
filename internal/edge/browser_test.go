package edge

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestBrowserRevocationLeavesNativeCredentialValid(t *testing.T) {
	registry := NewBrowserBindings()
	portal, media := randomID(), randomID()
	browser, native := randomID(), randomID()
	registry.browsers[portal] = browserSession{mediaID: media}
	registry.credentials[sha256.Sum256([]byte(browser))] = credential{portal: portal}
	registry.credentials[sha256.Sum256([]byte(native))] = credential{}

	ctx := context.Background()
	browserRequest := httptest.NewRequest(http.MethodGet, "/Videos/fixture/stream?ApiKey="+url.QueryEscape(browser), nil)
	if err := registry.Authorize(ctx, browserRequest); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("browser credential was accepted without its bound cookie")
	}
	browserRequest.AddCookie(browserCookie(mediaCookie, media, 0))
	if err := registry.Authorize(ctx, browserRequest); err != nil {
		t.Fatal(err)
	}

	nativeRequest := httptest.NewRequest(http.MethodGet, "/Users/Me", nil)
	nativeRequest.Header.Set("Authorization", `MediaBrowser Client="Fixture", Token="`+native+`"`)
	registry.remove(portal)
	if err := registry.Authorize(ctx, browserRequest); !errors.Is(err, ErrUnauthorized) {
		t.Fatal("browser credential remained authorized after portal logout")
	}
	if err := registry.Authorize(ctx, nativeRequest); err != nil {
		t.Fatal("portal logout affected the paired credential:", err)
	}
}
