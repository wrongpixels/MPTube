package download

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClearJobDirEmptiesAJobFolderOnly(t *testing.T) {
	root := t.TempDir()
	job := filepath.Join(root, "job-1700000000000000000-4242")
	if err := os.MkdirAll(job, 0o755); err != nil {
		t.Fatal(err)
	}
	left := filepath.Join(job, "song.webm")
	if err := os.WriteFile(left, []byte("half a file"), 0o644); err != nil {
		t.Fatal(err)
	}
	clearJobDir(filepath.Join(job, "song.%(ext)s"))
	if _, err := os.Stat(left); !os.IsNotExist(err) {
		t.Fatalf("the half file was kept: %v", err)
	}
	if _, err := os.Stat(job); err != nil {
		t.Fatalf("the job folder itself went: %v", err)
	}
	// A folder that is not a job folder is never touched.
	real := filepath.Join(root, "Downloads")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(real, "keep.mp3")
	if err := os.WriteFile(kept, []byte("music"), 0o644); err != nil {
		t.Fatal(err)
	}
	clearJobDir(filepath.Join(real, "song.%(ext)s"))
	if _, err := os.Stat(kept); err != nil {
		t.Fatalf("a folder that is not a job folder was emptied: %v", err)
	}
}

func TestParseDuration(t *testing.T) {
	text := "Input #0, mp3, from 'a.mp3':\n  Duration: 00:01:23.45, start: 0.025057, bitrate: 128 kb/s"
	if got := parseDuration(text); got < 83.4 || got > 83.5 {
		t.Fatalf("duration %v", got)
	}
	if got := parseDuration("no duration here"); got != 0 {
		t.Fatalf("no duration → %v", got)
	}
}
