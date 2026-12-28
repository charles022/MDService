package control

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestProjectionLinksAuthorizedFilesAndRemovesRevokedFiles(t *testing.T) {
	live := t.TempDir()
	const relative = "originals/test-member/files/sample.mkv"
	const household = "test-household"
	source := filepath.Join(live, relative)
	if err := os.MkdirAll(filepath.Dir(source), 0700); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte{0x1a, 0x45, 0xdf, 0xa3}); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	files := []MediaFile{{Source: relative, Member: "test-member", Category: "Movies", Name: "sample.mkv"}}
	if err := BuildProjection(live, household, files); err != nil {
		t.Fatal(err)
	}
	projected := filepath.Join(live, "projection", household, "mount", "library", "test-member", "Movies", "sample.mkv")
	originalInfo, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	projectedInfo, err := os.Stat(projected)
	if err != nil || !os.SameFile(originalInfo, projectedInfo) {
		t.Fatalf("projection did not hard-link the original: %v", err)
	}

	files[0].Name = "../sample.mkv"
	if err := BuildProjection(live, household, files); err == nil {
		t.Fatal("accepted a path outside the target library")
	}
	if err := BuildProjection(live, household, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(projected); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("revoked file remains in the mounted library: %v", err)
	}
	if _, err := os.Stat(source); err != nil {
		t.Fatal("revocation removed the original:", err)
	}
}

func TestProjectionRejectsOrphanSubtitlesAndImpostors(t *testing.T) {
	live := t.TempDir()
	id := func() string { return fmt.Sprintf("member-%x", rand.Text()[:6]) }
	owner, recipient, other := id(), id(), id()
	create := func(member, name string, content []byte) MediaFile {
		source := filepath.Join("originals", member, "files", name)
		absolute := filepath.Join(live, source)
		if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(absolute, content, 0600); err != nil {
			t.Fatal(err)
		}
		return MediaFile{Source: source, Member: recipient, Name: name, Category: "Movies"}
	}
	base := rand.Text()
	video := create(owner, base+".mkv", []byte{0x1a, 0x45, 0xdf, 0xa3})
	sub := create(owner, base+".en.vtt", []byte("WEBVTT\n"))
	if err := BuildProjection(live, "test-household", []MediaFile{video, sub}); err != nil {
		t.Fatal(err)
	}
	if err := BuildProjection(live, "test-household", []MediaFile{sub}); err == nil {
		t.Fatal("orphan sidecar accepted")
	}
	wrong := create(other, sub.Name, []byte("WEBVTT\n"))
	if err := BuildProjection(live, "test-household", []MediaFile{video, wrong}); err == nil {
		t.Fatal("subtitles attached across owners")
	}
	fake := create(other, base+".mp4", []byte(rand.Text()))
	if err := BuildProjection(live, "test-household", []MediaFile{fake}); err == nil {
		t.Fatal("renamed non-media file accepted")
	}
}
