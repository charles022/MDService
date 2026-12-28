// mdgateway serves the integration-stage HTTPS gateway.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"mdservice/internal/control"
	"mdservice/internal/edge"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:18443", "local HTTPS listen address")
	disposablePod := flag.Bool("disposable-pod", false, "permit a wildcard listener inside a disposable loopback-published pod")
	cert := flag.String("cert", "", "TLS certificate")
	key := flag.String("key", "", "TLS private key")
	socket := flag.String("control", "", "private infrastructure-manager socket")
	household := flag.String("household", "", "media household identifier")
	filesHost := flag.String("files-host", "", "Files request authority")
	mediaHost := flag.String("media-host", "", "Media request authority")
	filesUpstream := flag.String("files-upstream", "127.0.0.1:80", "Files backend")
	mediaUpstream := flag.String("media-upstream", "127.0.0.1:8096", "Media backend")
	flag.Parse()

	if *cert == "" || *key == "" || *socket == "" || *household == "" || *filesHost == *mediaHost {
		log.Fatal("TLS credentials, control socket, household and distinct Files and Media hosts are required")
	}
	host, _, err := net.SplitHostPort(*listen)
	if err != nil {
		log.Fatal(err)
	}
	if !net.ParseIP(host).IsLoopback() && !(*disposablePod && (host == "0.0.0.0" || host == "::")) {
		log.Fatal("the integration gateway requires a loopback listener")
	}
	for _, authority := range []string{*filesHost, *mediaHost, *filesUpstream, *mediaUpstream} {
		if err := checkAuthority(authority); err != nil {
			log.Fatal(err)
		}
	}

	filesOrigin := "https://" + *filesHost
	mediaOrigin := "https://" + *mediaHost
	bindings := edge.NewBrowserBindings()
	files := edge.Proxy(&url.URL{Scheme: "http", Host: *filesUpstream}, "")
	bindings.BindPortal(files, mediaOrigin)
	media := edge.Proxy(&url.URL{Scheme: "http", Host: *mediaUpstream}, filesOrigin)
	modify := media.ModifyResponse
	media.ModifyResponse = func(response *http.Response) error {
		if strings.EqualFold(response.Request.URL.Path, "/sso/OIDC/BackchannelLogout/morandata") {
			log.Printf("Jellyfin back-channel logout HTTP %d", response.StatusCode)
		}
		return modify(response)
	}
	manager := control.Client(*socket)
	guard := edge.Guard(bindings.BindMedia(media, *disposablePod, filesOrigin+"/index.php/apps/mdmedia/"),
		func(ctx context.Context, request *http.Request) (uint64, error) {
			if err := bindings.Authorize(ctx, request); err != nil {
				return 0, err
			}
			return control.CheckRevision(ctx, manager, *household)
		})

	server := &http.Server{
		Addr:              *listen,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Host {
			case *filesHost:
				files.ServeHTTP(w, r)
			case *mediaHost:
				guard.ServeHTTP(w, r)
			default:
				http.Error(w, "Unknown host", http.StatusMisdirectedRequest)
			}
		}),
	}
	log.Fatal(server.ListenAndServeTLS(*cert, *key))
}

func checkAuthority(authority string) error {
	if authority == "" {
		return errors.New("empty authority")
	}
	parsed, err := url.Parse("https://" + authority)
	if err != nil || parsed.Host != authority || parsed.Hostname() == "" ||
		parsed.User != nil || parsed.RequestURI() != "/" ||
		strings.ContainsAny(authority, "#\\?@ \t\n\r") {
		return fmt.Errorf("invalid authority %q", authority)
	}
	return nil
}
