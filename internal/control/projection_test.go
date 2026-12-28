package control

import (
	"errors"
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
