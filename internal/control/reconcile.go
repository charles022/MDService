package control

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

type Manifest struct {
	Members map[string]Member
	Files   []MediaFile
}

type backend struct {
	URL      string
	Username string
	Password string
	Plugin   map[string]any
	token    string
}

type Index map[string]map[int64]string

const pluginPath = "/Plugins/e1c020c5-3972-4b7b-9538-ee4934cc902c/Configuration"

var libraryTypes = map[string]string{
	"Movies": "movies", "Music": "music", "TV Shows": "tvshows",
	"Personal Videos": "homevideos", "Pictures": "homevideos",
}

func (b *backend) request(ctx context.Context, method, route string, payload, output any) error {
	var input io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		input = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, b.URL+route, input)
	if err != nil {
		return errors.New("invalid Jellyfin endpoint")
	}
	req.Header.Set("Content-Type", "application/json")
	auth := `MediaBrowser Client="MDService", Device="Reconciler", DeviceId="mdservice-reconciler", Version="1"`
	if b.token != "" {
		auth += `, Token="` + b.token + `"`
	}
	req.Header.Set("Authorization", auth)
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("Jellyfin request failed; check private network and server availability")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("Jellyfin %s %s HTTP %d", method, req.URL.Path, res.StatusCode)
	}
	if output != nil {
		if err := json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(output); err != nil {
			return errors.New("invalid Jellyfin response")
		}
	}
	return nil
}

func (b *backend) wait(ctx context.Context) error {
	for {
		var tasks []struct{ Key, State string }
		if err := b.request(ctx, "GET", "/ScheduledTasks", nil, &tasks); err != nil {
			return err
		}
		for _, task := range tasks {
			if task.Key == "RefreshLibrary" && task.State == "Idle" {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return errors.New("Jellyfin scan did not complete")
		case <-time.After(time.Second):
		}
	}
}

type folder struct {
	ItemId         string
	Name           string
	Locations      []string
	LibraryOptions struct{ EnableInternetProviders bool }
}

func roleHash(id, uid string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(id+"/"+uid)))[:24]
}

// Only roster-matched roots are eligible for browsing and artwork. Re-read the
// concrete item IDs after the scan because new roots do not have IDs at setup.
func (b *backend) addRoots(ctx context.Context, id string, members map[string]Member, direct grants) error {
	var folders []folder
	if err := b.request(ctx, "GET", "/Library/VirtualFolders", nil, &folders); err != nil {
		return err
	}
	roots := map[string]folder{}
	seen := map[string]bool{}
	for _, root := range folders {
		if !jellyfinID.MatchString(root.ItemId) || seen[root.ItemId] {
			return errors.New("ambiguous library identifier")
		}
		roots[root.Name] = root
		seen[root.ItemId] = true
	}
	for uid := range members {
		if direct[uid] == nil {
			direct[uid] = map[string]grant{}
		}
		for category := range libraryTypes {
			name := category + " " + roleHash(id, uid)[:10]
			root, ok := roots[name]
			if !ok || root.LibraryOptions.EnableInternetProviders ||
				!slices.Equal(root.Locations, []string{path.Join("/media/library", uid, category)}) {
				return errors.New("library identity or privacy policy could not be verified")
			}
			direct[uid][root.ItemId] = grant{MetadataOnly: true}
			delete(roots, name)
		}
	}
	if len(roots) != 0 {
		return errors.New("unexpected library after scan")
	}
	return nil
}

func (b *backend) configure(ctx context.Context, id string, members map[string]Member) error {
	var folders []folder
	if err := b.request(ctx, "GET", "/Library/VirtualFolders", nil, &folders); err != nil {
		return err
	}
	existing := map[string]folder{}
	for _, library := range folders {
		existing[library.Name] = library
	}
	roles := []map[string]any{}
	for uid := range members {
		hash := roleHash(id, uid)
		var names []string
		for category, collection := range libraryTypes {
			name := category + " " + hash[:10]
			location := path.Join("/media/library", uid, category)
			names = append(names, name)
			library, found := existing[name]
			if found {
				if !slices.Equal(library.Locations, []string{location}) || library.LibraryOptions.EnableInternetProviders {
					return errors.New("unexpected Jellyfin library path or external metadata policy")
				}
				delete(existing, name)
				continue
			}
			params := url.Values{"name": {name}, "paths": {location}, "collectionType": {collection}, "refreshLibrary": {"false"}}
			options := map[string]any{"LibraryOptions": map[string]any{
				"EnableInternetProviders": false, "EnableRealtimeMonitor": false,
				"SaveLocalMetadata": false, "SaveSubtitlesWithMedia": false,
				"SubtitleDownloadLanguages": []string{}, "DisabledSubtitleFetchers": []string{"Open Subtitles"},
				"AutomaticRefreshIntervalDays": 0,
			}}
			if err := b.request(ctx, "POST", "/Library/VirtualFolders?"+params.Encode(), options, nil); err != nil {
				return err
			}
		}
		slices.Sort(names)
		roles = append(roles, map[string]any{"RoleName": "mdm-" + hash, "LibraryNames": names, "EnableAllLibraries": false, "IsAdministrator": false})
	}
	for name := range existing {
		if !managedFolder.MatchString(name) {
			return errors.New("unmanaged library on household server")
		}
		params := url.Values{"name": {name}, "refreshLibrary": {"false"}}
		if err := b.request(ctx, "DELETE", "/Library/VirtualFolders?"+params.Encode(), nil, nil); err != nil {
			return err
		}
	}
	b.Plugin["AllowedGroups"] = []string{id}
	b.Plugin["RoleMappings"] = roles
	b.Plugin["ManageUserPolicy"] = true
	b.Plugin["ManageLibraryAccess"] = true
	b.Plugin["FallbackRole"] = ""
	return b.request(ctx, "POST", pluginPath, b.Plugin, nil)
}

var managedFolder = regexp.MustCompile(`^(Movies|TV Shows|Music|Personal Videos|Pictures) [a-f0-9]{10}$`)
var jellyfinID = regexp.MustCompile(`^[a-f0-9]{32}$`)

func (b *backend) index(ctx context.Context, files []MediaFile) (Index, error) {
	expected := make(map[string]MediaFile)
	for _, file := range files {
		if !subtitle(file.Name) {
			expected[path.Join("/media/library", file.Member, file.Category, file.Name)] = file
		}
	}
	index := Index{}
	for start := 0; ; {
		var page struct {
			Items            []struct{ Id, Path string }
			TotalRecordCount int
		}
		route := fmt.Sprintf("/Items?Recursive=true&Fields=Path&IncludeItemTypes=Movie,Video,Episode,MusicVideo,Photo,Audio&StartIndex=%d&Limit=250", start)
		if err := b.request(ctx, "GET", route, nil, &page); err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			file, ok := expected[item.Path]
			if !ok || !jellyfinID.MatchString(item.Id) {
				return nil, errors.New("Jellyfin returned an unrecognized item; verify scan and library roots")
			}
			if index[file.Member] == nil {
				index[file.Member] = make(map[int64]string)
			}
			index[file.Member][file.ID] = item.Id
			delete(expected, item.Path)
		}
		start += len(page.Items)
		if start >= page.TotalRecordCount {
			break
		}
		if len(page.Items) == 0 {
			return nil, errors.New("incomplete Jellyfin item list")
		}
	}
	if len(expected) != 0 {
		return nil, fmt.Errorf("%d media items missing from Jellyfin; check formats and folder layout", len(expected))
	}
	return index, nil
}

func (b *backend) synchronize(ctx context.Context, id string, view Manifest, direct grants) (Index, error) {
	var auth struct{ AccessToken string }
	if err := b.request(ctx, "POST", "/Users/AuthenticateByName", map[string]string{"Username": b.Username, "Pw": b.Password}, &auth); err != nil {
		return nil, err
	}
	if auth.AccessToken == "" {
		return nil, errors.New("Jellyfin administrator authentication failed")
	}
	b.token = auth.AccessToken
	defer b.request(ctx, "POST", "/Sessions/Logout", nil, nil)
	if err := b.wait(ctx); err != nil {
		return nil, err
	}
	if err := b.configure(ctx, id, view.Members); err != nil {
		return nil, err
	}
	var index Index
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if err := b.request(ctx, "POST", "/Library/Refresh", nil, nil); err != nil {
			return nil, err
		}
		time.Sleep(time.Second)
		if err := b.wait(ctx); err != nil {
			return nil, err
		}
		index, err = b.index(ctx, view.Files)
		if err == nil {
			if err := b.addRoots(ctx, id, view.Members, direct); err != nil {
				return nil, err
			}
			return index, nil
		}
	}
	return nil, err
}

// Reconcile holds the single-writer lock through indexing and staging.
// Events can always invalidate the view during a scan. A stale writer must
// never be able to replace an already published newer projection.
func Reconcile(ctx context.Context, socket, live, secrets, id string, revision uint64, view Manifest) (Index, error) {
	if !validID.MatchString(id) || view.Members == nil {
		return nil, errors.New("invalid household manifest")
	}
	secret := filepath.Join(secrets, id+".json")
	mode, err := os.Lstat(secret)
	if err != nil || !mode.Mode().IsRegular() || mode.Mode().Perm()&0077 != 0 {
		return nil, errors.New("private household credentials required")
	}
	data, err := os.ReadFile(secret)
	var server backend
	if err != nil || json.Unmarshal(data, &server) != nil || server.Plugin == nil || server.Username == "" || server.Password == "" {
		return nil, errors.New("invalid household credentials")
	}
	upstream, err := url.Parse(server.URL)
	if err != nil || upstream.Host == "" || upstream.User != nil || upstream.Path != "" || upstream.Scheme != "http" || upstream.RawQuery != "" || upstream.Fragment != "" {
		return nil, errors.New("expected private Jellyfin HTTP origin")
	}
	files := make([]MediaFile, 0, len(view.Files))
	for _, file := range view.Files {
		if _, ok := view.Members[file.Member]; !ok || file.ID < 1 {
			return nil, errors.New("invalid media member or identifier")
		}
		parts := strings.SplitN(file.Source, "/", 4)
		if len(parts) < 4 {
			return nil, errors.New("invalid media path")
		}
		if _, ok := view.Members[parts[1]]; !ok {
			return nil, errors.New("inactive media owner")
		}
		if subtitle(file.Name) && !associated(file, view.Files) {
			continue
		}
		files = append(files, file)
	}
	view.Files = files
	lock, err := os.OpenFile(filepath.Join(filepath.Dir(socket), id+".index.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, errors.New("indexing already in progress")
	}
	client := Client(socket)
	route := "/households/" + id
	current, err := ControlRequest(client, "GET", route, "")
	var state Household
	if err != nil || json.Unmarshal(current, &state) != nil || state.Revision != revision || state.Published == revision || len(state.Outstanding) != 0 {
		return nil, ErrConflict
	}
	if err := buildLibraries(live, id, files, view.Members); err != nil {
		return nil, err
	}
	direct := make(grants)
	index, err := server.synchronize(ctx, id, view, direct)
	if err != nil {
		return nil, err
	}
	err = bindings(view, index, direct)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(map[string]any{"revision": revision, "members": view.Members, "direct": direct})
	if err != nil {
		return nil, err
	}
	if _, err := ControlRequest(client, "POST", route+"/stage", string(payload)); err != nil {
		return nil, err
	}
	return index, nil
}
