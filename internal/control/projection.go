package control

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
)

type MediaFile struct {
	Share string
	// Source is the locally verified path relative to the live subvolume.
	ID       int64
	Source   string
	Member   string
	Category string
	// Name preserves library layout under the member and category.
	Name string
}

var mediaExtensions = map[string]map[string]bool{
	"Movies":          {".mkv": true, ".mp4": true, ".mov": true, ".webm": true, ".m4v": true},
	"TV Shows":        {".mkv": true, ".mp4": true, ".mov": true, ".webm": true, ".m4v": true},
	"Personal Videos": {".mkv": true, ".mp4": true, ".mov": true, ".webm": true, ".m4v": true},
	"Music":           {".flac": true, ".m4a": true, ".mp3": true, ".ogg": true, ".opus": true, ".wav": true},
	"Pictures":        {".avif": true, ".gif": true, ".jpeg": true, ".jpg": true, ".png": true, ".webp": true},
}

func safePath(value string) bool {
	return value != "." && filepath.IsLocal(value) && filepath.ToSlash(filepath.Clean(value)) == value &&
		!strings.ContainsAny(value, "\\\x00")
}

// BuildProjection accepts a full, authoritative manifest. Callers keep the
// household closed during replacement and wait for Jellyfin indexing before
// publishing the corresponding journal revision.
func BuildProjection(live, household string, files []MediaFile) error {
	return buildLibraries(live, household, files, nil)
}

func buildLibraries(live, household string, files []MediaFile, members map[string]Member) error {
	if !validID.MatchString(household) {
		return errors.New("invalid household identifier")
	}
	root, err := os.OpenRoot(live)
	if err != nil {
		return err
	}
	defer root.Close()

	privatePath := filepath.Join(live, "projection", household)
	if err := root.MkdirAll(path.Join("projection", household, "mount"), 0750); err != nil {
		return err
	}
	lock, err := root.OpenFile(path.Join("projection", household, ".projection.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("household already has a projection writer")
	}
	stageDir, err := os.MkdirTemp(privatePath, ".staging-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stageDir)
	if err := os.Chmod(stageDir, 0750); err != nil {
		return err
	}
	stage := path.Join("projection", household, filepath.Base(stageDir))
	for uid := range members {
		if !validID.MatchString(uid) {
			return errors.New("invalid library owner")
		}
		for category := range mediaExtensions {
			dir := path.Join(stage, uid, category)
			if err := root.MkdirAll(dir, 0750); err != nil {
				return err
			}
			// Jellyfin skips validation of empty library roots as offline.
			// Keep an inert marker so deleting the last file removes its index.
			if err := root.WriteFile(path.Join(dir, ".online"), nil, 0600); err != nil {
				return err
			}
		}
	}
	for _, file := range files {
		if subtitle(file.Name) && !associated(file, files) {
			return errors.New("subtitle has no authorized video")
		}
		if err := linkMedia(root, stage, file); err != nil {
			return fmt.Errorf("project authorized media: %w", err)
		}
	}
	if err := filepath.WalkDir(stageDir, func(directory string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || !entry.IsDir() {
			return walkErr
		}
		return syncDirectory(directory)
	}); err != nil {
		return err
	}

	current := path.Join("projection", household, "mount", "library")
	previous := path.Join("projection", household, ".previous")
	if err := root.RemoveAll(previous); err != nil {
		return err
	}
	if err := root.Rename(current, previous); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := root.Rename(stage, current); err != nil {
		// The journal keeps access closed. Retry rebuilds the full view.
		return err
	}
	if err := root.RemoveAll(previous); err != nil {
		return err
	}
	if err := syncDirectory(filepath.Join(privatePath, "mount")); err != nil {
		return err
	}
	return syncDirectory(privatePath)
}

func syncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}

func linkMedia(root *os.Root, stage string, file MediaFile) error {
	if !validID.MatchString(file.Member) || !safePath(file.Source) || !safePath(file.Name) ||
		!strings.HasPrefix(file.Source, "originals/") ||
		!mediaExtensions[file.Category][strings.ToLower(path.Ext(file.Name))] && !(subtitle(file.Name) && mediaExtensions[file.Category][".mp4"]) ||
		!strings.EqualFold(path.Ext(file.Source), path.Ext(file.Name)) {
		return errors.New("invalid media manifest entry")
	}

	parts := strings.SplitN(file.Source, "/", 4)
	if len(parts) != 4 || parts[2] != "files" || !validID.MatchString(parts[1]) {
		return errors.New("media must originate in a local member Files tree")
	}
	directory := ""
	for _, component := range strings.Split(path.Dir(file.Source), "/") {
		directory = path.Join(directory, component)
		info, err := root.Lstat(directory)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return errors.New("media source uses a non-directory path component")
		}
	}
	source, err := root.Lstat(file.Source)
	if err != nil {
		return err
	}
	if !source.Mode().IsRegular() {
		return errors.New("media source is not a regular file")
	}
	destination := path.Join(stage, file.Member, file.Category, file.Name)
	if err := root.MkdirAll(path.Dir(destination), 0750); err != nil {
		return err
	}
	if err := root.Link(file.Source, destination); err != nil {
		return err
	}
	linked, err := root.Lstat(destination)
	if err != nil {
		return err
	}
	if !os.SameFile(source, linked) {
		return errors.New("media source changed during projection")
	}
	return validateFormat(root, destination)
}
