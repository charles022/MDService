// mdgateway binds authenticated Nextcloud sessions and paired devices to
// isolated household media origins. The only management interface is Unix.
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"mdservice/internal/control"
	"mdservice/internal/edge"
)

type route struct {
	Host, Upstream string
	Streams        int
}

func main() {
	listen := flag.String("listen", "127.0.0.1:18443", "HTTPS listen address")
	cert := flag.String("cert", "", "TLS certificate")
	key := flag.String("key", "", "TLS private key")
	socket := flag.String("control", "", "private infrastructure-manager socket")
	devices := flag.String("devices", "", "device administration Unix socket")
	state := flag.String("state", "", "paired device registry")
	config := flag.String("config", "", "household route table")
	filesHost := flag.String("files-host", "", "Files request authority")
	filesUpstream := flag.String("files-upstream", "127.0.0.1:80", "Files backend")
	flag.Parse()
	if *cert == "" || *key == "" || !filepath.IsAbs(*socket) || !filepath.IsAbs(*state) || !filepath.IsAbs(*devices) {
		log.Fatal("TLS credentials, control socket, registry and device socket are required")
	}
	if _, err := tls.LoadX509KeyPair(*cert, *key); err != nil {
		log.Fatal(err)
	}
	for _, authority := range []string{*filesHost, *filesUpstream} {
		if err := checkAuthority(authority); err != nil {
			log.Fatal(err)
		}
	}
	bindings, err := edge.OpenBindings(*state, *filesUpstream, *filesHost)
	if err != nil {
		log.Fatal(err)
	}
	var current atomic.Pointer[routing]
	manager := control.Client(*socket)
	load := func() error {
		table, err := loadRoutes(*config, *filesHost, *filesUpstream, bindings, manager, current.Load())
		if err == nil {
			current.Store(table)
		}
		return err
	}
	if err := load(); err != nil {
		log.Fatal(err)
	}
	reload := make(chan os.Signal, 1)
	signal.Notify(reload, syscall.SIGHUP)
	go func() {
		for range reload {
			if err := load(); err != nil {
				log.Print("Cannot reload household routes. Previous table retained.")
			}
		}
	}()
	deviceSocket, err := listenDevices(*devices)
	if err != nil {
		log.Fatal(err)
	}
	defer deviceSocket.Close()
	admin := &http.Server{Handler: bindings.Devices(), ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second}
	go func() { log.Fatal(admin.Serve(deviceSocket)) }()
	server := &http.Server{
		Addr: *listen, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second,
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: func(_ *tls.ClientHelloInfo) (*tls.Certificate, error) {
			pair, err := tls.LoadX509KeyPair(*cert, *key)
			return &pair, err
		}},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if handler := current.Load().handlers[r.Host]; handler != nil {
				handler.ServeHTTP(w, r)
				return
			}
			http.Error(w, "Unknown host", http.StatusMisdirectedRequest)
		}),
	}
	log.Fatal(server.ListenAndServeTLS("", ""))
}

func listenDevices(name string) (net.Listener, error) {
	dir, err := os.Lstat(filepath.Dir(name))
	if err != nil || !dir.IsDir() || dir.Mode().Perm() != 0750 {
		return nil, errors.New("device socket requires a 0750 directory")
	}
	if info, err := os.Lstat(name); err == nil {
		if info.Mode().Type() != os.ModeSocket {
			return nil, errors.New("occupied device socket path")
		}
		conn, err := net.DialTimeout("unix", name, time.Second)
		if err == nil {
			conn.Close()
			return nil, errors.New("device socket in use")
		}
		if !errors.Is(err, syscall.ECONNREFUSED) {
			return nil, err
		}
		if err := os.Remove(name); err != nil {
			return nil, err
		}
	}
	l, err := net.Listen("unix", name)
	if err != nil {
		return nil, err
	}
	if err = os.Chown(name, -1, 33); err == nil {
		err = os.Chmod(name, 0660)
	}
	if err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

func checkAuthority(authority string) error {
	if authority == "" {
		return errors.New("empty authority")
	}
	parsed, err := url.Parse("https://" + authority)
	if err != nil || parsed.Host != authority || parsed.Hostname() == "" || parsed.User != nil || parsed.RequestURI() != "/" || strings.ContainsAny(authority, "#\\?@ \t\n\r") {
		return fmt.Errorf("invalid authority %q", authority)
	}
	return nil
}

type routing struct {
	routes   map[string]route
	handlers map[string]http.Handler
}

// Publish a complete table in one step. Unchanged households retain in-flight
// checks, stream accounting, browser bindings and paired devices.
func loadRoutes(config, filesHost, filesUpstream string, bindings *edge.BrowserBindings, manager *http.Client, previous *routing) (*routing, error) {
	var routes map[string]route
	data, err := os.ReadFile(config)
	if err != nil || json.Unmarshal(data, &routes) != nil || routes == nil {
		return nil, errors.New("invalid route table")
	}
	filesOrigin := "https://" + filesHost
	files := edge.Proxy(&url.URL{Scheme: "http", Host: filesUpstream}, "")
	origins := map[string]bool{}
	handlers := map[string]http.Handler{filesHost: edge.FilesPolicy(files)}

	for id, rt := range routes {
		if !regexp.MustCompile(`^[a-z][a-z0-9-]{1,62}$`).MatchString(id) || checkAuthority(rt.Host) != nil || checkAuthority(rt.Upstream) != nil || rt.Streams < 1 || handlers[rt.Host] != nil {
			return nil, errors.New("invalid or duplicate household route")
		}
		origin := "https://" + rt.Host
		origins[origin] = true
		if previous != nil && previous.routes[id] == rt {
			handlers[rt.Host] = previous.handlers[rt.Host]
			continue
		}
		proxy := edge.Proxy(&url.URL{Scheme: "http", Host: rt.Upstream}, filesOrigin)
		media := bindings.BindMedia(proxy, filesOrigin+"/index.php/apps/mdmedia/", origin)
		handlers[rt.Host] = edge.Guard(edge.LimitStreams(media, rt.Streams), func(ctx context.Context, r *http.Request) (uint64, error) {
			uid, err := bindings.Identity(ctx, r)
			if err != nil {
				return 0, err
			}
			if uid == "" {
				if edge.PublicMedia(r) {
					return 1, nil
				}
				return 0, edge.ErrUnauthorized
			}
			item, err := edge.ContentID(r)
			if err != nil {
				return 0, err
			}
			var epoch uint64
			if item != "" && control.DirectItem(r) == "" {
				epoch, err = control.CheckItemRevision(ctx, manager, id, uid, item)
			} else {
				epoch, err = control.CheckRevision(ctx, manager, id, uid, r)
			}
			if errors.Is(err, control.ErrForbidden) {
				return 0, edge.ErrUnauthorized
			}
			return epoch, err
		})
	}
	bindings.BindPortal(files, origins)
	return &routing{routes, handlers}, nil
}
