package edge

import (
	"context"
	"errors"
	"net/http"
	"time"
)

type Authorization func(context.Context, *http.Request) (uint64, error)

// Guard authorizes each request and watches the authorization revision for its
// entire lifetime. Any uncertainty cancels the upstream request, including a
// tunneled WebSocket. Buffered bytes already sent to the client are irreversible.
func Guard(upstream http.Handler, authorize Authorization) http.Handler {
	const interval = time.Second
	const deadline = 1500 * time.Millisecond

	check := func(ctx context.Context, request *http.Request) (uint64, error) {
		ctx, cancel := context.WithTimeout(ctx, deadline)
		defer cancel()
		return authorize(ctx, request)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		revision, err := check(r.Context(), r)
		if errors.Is(err, ErrUnauthorized) {
			http.Error(w, "Media session is not authorized", http.StatusUnauthorized)
			return
		}
		if err != nil || revision == 0 {
			http.Error(w, "Media authorization unavailable", http.StatusServiceUnavailable)
			return
		}
		ctx, cancel := context.WithCancel(r.Context())
		stopped := make(chan struct{})
		defer func() {
			cancel()
			<-stopped
		}()
		request := r.Clone(ctx)
		go func() {
			defer close(stopped)
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					current, err := check(ctx, request)
					if err != nil || current != revision {
						// A slow client can block the downstream write even
						// after the upstream request has been canceled.
						_ = http.NewResponseController(w).SetWriteDeadline(time.Now())
						cancel()
						return
					}
				}
			}
		}()
		upstream.ServeHTTP(w, request)
	})
}
