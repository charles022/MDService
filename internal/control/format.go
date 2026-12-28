package control

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

var subtitleSuffix = regexp.MustCompile(`(?i)(\.[a-z]{2,8}(-[a-z]{2,4})?){0,3}\.(srt|vtt|ass|ssa)$`)

func subtitle(name string) bool {
	return subtitleSuffix.MatchString(name)
}

// Both the sidecar and the referenced video must appear in the authoritative
// manifest. Do not search the owner's directory for companion files.
func associated(sub MediaFile, files []MediaFile) bool {
	for _, video := range files {
		if video.Member != sub.Member || video.Category != sub.Category || subtitle(video.Name) {
			continue
		}
		source := strings.TrimSuffix(video.Source, path.Ext(video.Source))
		name := strings.TrimSuffix(video.Name, path.Ext(video.Name))
		suffix, ok := strings.CutPrefix(sub.Source, source)
		if ok && subtitleSuffix.FindString(suffix) == suffix && sub.Name == name+suffix {
			return true
		}
	}
	return false
}

// Validate container signatures independently of filename and Nextcloud MIME.
func validateFormat(root *os.Root, destination string) error {
	file, err := root.Open(destination)
	if err != nil {
		return err
	}
	defer file.Close()
	buf := make([]byte, 4096)
	n, err := file.Read(buf)
	if err != nil && err != io.EOF {
		return err
	}
	header := buf[:n]
	prefix := func(sig string) bool { return bytes.HasPrefix(header, []byte(sig)) }
	var valid bool
	switch strings.ToLower(path.Ext(destination)) {
	case ".srt", ".vtt", ".ass", ".ssa":
		if !utf8.Valid(bytes.TrimRight(header, "\x00")) || bytes.IndexByte(header, 0) >= 0 {
			break
		}
		text := strings.TrimSpace(strings.TrimPrefix(string(header), "\ufeff"))
		valid = strings.HasPrefix(text, "WEBVTT") || strings.Contains(text, " --> ") || strings.HasPrefix(text, "[Script Info]")
	case ".mkv", ".webm":
		valid = prefix("\x1a\x45\xdf\xa3")
	case ".mp4", ".mov", ".m4v", ".m4a", ".avif":
		valid = n > 12 && (string(header[4:8]) == "ftyp" || path.Ext(destination) == ".mov" && string(header[4:8]) == "moov")
	case ".flac":
		valid = prefix("fLaC")
	case ".mp3":
		valid = prefix("ID3") || n >= 2 && header[0] == 0xff && header[1]&0xe0 == 0xe0
	case ".ogg", ".opus":
		valid = prefix("OggS")
	case ".wav":
		valid = prefix("RIFF") && n >= 12 && string(header[8:12]) == "WAVE"
	case ".jpg", ".jpeg":
		valid = prefix("\xff\xd8\xff")
	case ".webp":
		valid = prefix("RIFF") && n >= 12 && string(header[8:12]) == "WEBP"
	case ".gif":
		valid = prefix("GIF87a") || prefix("GIF89a")
	case ".png":
		valid = prefix("\x89PNG\r\n\x1a\n")
	}
	if !valid {
		return errors.New("media header does not match its extension")
	}
	return nil
}
