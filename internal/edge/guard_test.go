package edge

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

func TestGuardCancelsInFlightProxyOnRevocation(t *testing.T) {
	var revision atomic.Uint64
	revision.Store(1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "500")
		_, _ = io.WriteString(w, "stream-open")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(upstream.Close)
	target, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}

	guard := Guard(Proxy(target, ""), func(_ context.Context, _ *http.Request) (uint64, error) {
		return revision.Load(), nil
	})
	gateway := httptest.NewServer(guard)
	t.Cleanup(gateway.Close)
	client := gateway.Client()
	client.Timeout = 4 * time.Second
	response, err := client.Get(gateway.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	revision.Store(0)
	start := time.Now()
	body, err := io.ReadAll(response.Body)
	if err == nil || len(body) != len("stream-open") || time.Since(start) > 3*time.Second {
		t.Fatalf("stream was not cut off after revocation: length %d, error %v", len(body), err)
	}
	denied := httptest.NewRecorder()
	guard.ServeHTTP(denied, httptest.NewRequest(http.MethodGet, "/", nil))
	if denied.Code != http.StatusServiceUnavailable {
		t.Fatalf("new request after revocation returned %d", denied.Code)
	}
}
