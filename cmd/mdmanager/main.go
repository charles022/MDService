package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"mdservice/internal/control"
)

func main() {
	socket := flag.String("socket", "", "path to the private operator Unix socket")
	status := flag.String("status", "", "path to the read-only gateway socket")
	events := flag.String("events", "", "path to the scoped Nextcloud event socket")
	eventGroup := flag.Int("event-group", -1, "group allowed to connect to the event socket")
	state := flag.String("state", "", "path to the reconciliation journal")
	live := flag.String("live", "", "live subvolume for a projection")
	secrets := flag.String("secrets", "/secrets", "private per-household configuration")
	manifest := flag.String("manifest", "", "trusted media manifest for a projection")
	flag.Parse()
	if !filepath.IsAbs(*socket) || flag.NArg() == 0 {
		log.Fatal("usage: mdmanager -socket /private/control.sock serve|status|create|begin|expire|end|project|reconcile|publish [household] [value]")
	}
	args := flag.Args()
	if args[0] == "serve" {
		if !filepath.IsAbs(*state) || len(args) != 1 {
			log.Fatal("serve requires an absolute journal path")
		}
		log.Fatal(serve(*socket, *state, *status, *events, *eventGroup))
	}
	if args[0] == "reconcile" {
		if len(args) != 3 || !filepath.IsAbs(*live) || !filepath.IsAbs(*secrets) {
			log.Fatal("reconcile requires private credentials, a live root, household and revision")
		}
		revision, err := strconv.ParseUint(args[2], 10, 64)
		if err != nil || revision == 0 {
			log.Fatal("invalid reconciliation revision")
		}
		var view control.Manifest
		decoder := json.NewDecoder(os.Stdin)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&view) != nil || decoder.Decode(new(any)) != io.EOF {
			log.Fatal("invalid Nextcloud manifest")
		}
		index, err := control.Reconcile(context.Background(), *socket, *live, *secrets, args[1], revision, view)
		if err != nil {
			log.Fatal(err)
		}
		if err := json.NewEncoder(os.Stdout).Encode(index); err != nil {
			log.Fatal("index write failed")
		}
		return
	}
	if args[0] == "project" {
		if len(args) != 3 || !filepath.IsAbs(*live) || !filepath.IsAbs(*manifest) {
			log.Fatal("project requires -live and -manifest paths, a household identifier and a journal revision")
		}
		revision, err := strconv.ParseUint(args[2], 10, 64)
		if err != nil || revision == 0 {
			log.Fatal("invalid projection revision")
		}
		if err := project(*socket, *live, *manifest, args[1], revision); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := command(*socket, args); err != nil {
		log.Fatal(err)
	}
}

func project(socket, live, manifest, household string, revision uint64) error {
	if strings.ContainsAny(household, "/?#%") {
		return errors.New("invalid household identifier")
	}
	client := control.Client(socket)
	check := func() error {
		body, err := control.ControlRequest(client, http.MethodGet, "/households/"+household, "")
		if err != nil {
			return err
		}
		var status control.Household
		if err := json.Unmarshal(body, &status); err != nil {
			return err
		}
		if status.Ready() || status.Revision != revision || len(status.Outstanding) != 0 {
			return control.ErrConflict
		}
		return nil
	}
	if err := check(); err != nil {
		return err
	}
	input, err := os.Open(manifest)
	if err != nil {
		return err
	}
	defer input.Close()
	var files []control.MediaFile
	decoder := json.NewDecoder(input)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&files); err != nil {
		return fmt.Errorf("decode permission manifest: %w", err)
	}
	if err := control.BuildProjection(live, household, files); err != nil {
		return err
	}
	return check()
}

func serve(socket, state, status, events string, eventGroup int) error {
	for _, directory := range []string{filepath.Dir(socket), filepath.Dir(state)} {
		info, err := os.Stat(directory)
		if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
			return errors.New("socket and journal require private directories")
		}
	}
	lock, err := os.OpenFile(state+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("journal already has a writer")
	}

	listener, err := listenUnix(socket, 0600, -1)
	if err != nil {
		return err
	}
	defer listener.Close()
	journal := control.NewJournal(state)
	if err := journal.RequireRecovery(); err != nil {
		return err
	}
	if status != "" {
		dir := filepath.Dir(status)
		info, err := os.Lstat(dir)
		if !filepath.IsAbs(status) || dir == filepath.Dir(socket) || dir == filepath.Dir(state) ||
			err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
			return errors.New("gateway status socket requires a separate private directory")
		}
		reader, err := listenUnix(status, 0600, -1)
		if err != nil {
			return err
		}
		defer reader.Close()
		go func() {
			_ = newServer(control.StatusHandler(journal)).Serve(reader)
			_ = listener.Close()
		}()
	}
	if events != "" {
		if !filepath.IsAbs(events) || eventGroup < 1 || filepath.Dir(events) == filepath.Dir(socket) {
			return errors.New("event socket requires a separate directory and a non-root group")
		}
		dir, err := os.Lstat(filepath.Dir(events))
		if err != nil || !dir.IsDir() || dir.Mode().Perm() != 0750 {
			return errors.New("event socket requires a group-traversable directory with mode 0750")
		}
		eventSocket, err := listenUnix(events, 0660, eventGroup)
		if err != nil {
			return err
		}
		defer eventSocket.Close()
		go func() {
			_ = newServer(control.EventHandler(journal)).Serve(eventSocket)
			_ = listener.Close()
		}()
	}
	return newServer(control.ControlHandler(journal)).Serve(listener)
}

func listenUnix(socket string, mode fs.FileMode, group int) (net.Listener, error) {
	info, err := os.Lstat(socket)
	if err == nil {
		if info.Mode().Type() != os.ModeSocket {
			return nil, errors.New("control socket path is occupied")
		}
		conn, dialErr := net.DialTimeout("unix", socket, time.Second)
		if dialErr == nil {
			conn.Close()
			return nil, errors.New("control socket is in use")
		}
		if !errors.Is(dialErr, syscall.ECONNREFUSED) {
			return nil, dialErr
		}
		if err := os.Remove(socket); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return nil, err
	}
	if group >= 0 {
		if err := os.Chown(socket, -1, group); err != nil {
			listener.Close()
			return nil, err
		}
	}
	if err := os.Chmod(socket, mode); err != nil {
		listener.Close()
		return nil, err
	}
	return listener, nil
}

func newServer(handler http.Handler) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
	}
}

func command(socket string, args []string) error {
	if len(args) < 2 || strings.ContainsAny(args[1], "/?#%") {
		return errors.New("a household identifier is required")
	}
	action, id := args[0], args[1]
	endpoint := "/households/" + id
	method, payload, count := http.MethodPost, "", 2
	switch action {
	case "status":
		method = http.MethodGet
	case "create":
	case "begin", "expire":
		endpoint += "/" + action
	case "end", "publish":
		endpoint += "/" + action
		count = 3
	default:
		return errors.New("unknown command")
	}
	if len(args) != count {
		return errors.New("incorrect number of command arguments")
	}
	if action == "end" {
		payload = fmt.Sprintf(`{"operation":%q}`, args[2])
	}
	if action == "publish" {
		for _, digit := range args[2] {
			if digit < '0' || digit > '9' {
				return errors.New("revision must be an unsigned integer")
			}
		}
		payload = fmt.Sprintf(`{"revision":%s}`, args[2])
	}
	data, err := control.ControlRequest(control.Client(socket), method, endpoint, payload)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(data)
	return err
}
