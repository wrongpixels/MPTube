package download

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"youtubemp3/internal/procutil"
	"youtubemp3/internal/trim"
)

var durationLine = regexp.MustCompile(`Duration:\s*(\d+):(\d{2}):(\d{2}(?:\.\d+)?)`)

// parseDuration reads the "Duration: H:MM:SS.ss" line ffmpeg prints for its input, in seconds.
// Zero means ffmpeg did not state one.
func parseDuration(text string) float64 {
	said := durationLine.FindStringSubmatch(text)
	if said == nil {
		return 0
	}
	hours, _ := strconv.Atoi(said[1])
	minutes, _ := strconv.Atoi(said[2])
	seconds, _ := strconv.ParseFloat(said[3], 64)
	return float64(hours)*3600 + float64(minutes)*60 + seconds
}

// ProducedSeconds is the length of a file as ffmpeg states it. ffmpeg has no "print the duration" flag:
// it prints the input's details on stderr and then refuses to run without an output, which is fine here.
func ProducedSeconds(ctx context.Context, ffmpeg, file string) float64 {
	out, _ := procutil.CommandContext(ctx, ffmpeg, "-hide_banner", "-i", file).CombinedOutput()
	return parseDuration(string(out))
}

// CutFile cuts file to [from, from+length) on the audio alone: `-c copy` costs one frame (26 ms) and no
// re-encode. The cut replaces the file only when ffmpeg succeeded.
func CutFile(ctx context.Context, ffmpeg, file string, from, length float64) error {
	cut := file + ".cut.mp3"
	_ = os.Remove(cut)
	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-ss", fmt.Sprintf("%.3f", from),
		"-t", fmt.Sprintf("%.3f", length),
		"-i", file, "-c", "copy", cut,
	}
	out, err := procutil.CommandContext(ctx, ffmpeg, args...).CombinedOutput()
	if err != nil {
		_ = os.Remove(cut)
		return fmt.Errorf("trim cut failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	if _, err := os.Stat(cut); err != nil {
		return fmt.Errorf("trim cut produced no file")
	}
	if err := os.Remove(file); err != nil {
		_ = os.Remove(cut)
		return err
	}
	return os.Rename(cut, file)
}

// CutJob trims the mp3 a section download produced to the range that was asked for.
//
// `--download-sections` lands on the fragment boundary before the start, so the file is longer than the
// range; the length gives the real start away (`trim.ExactCut`). A file that is already the range, or one
// whose length says nothing about its start, is left alone; a cut that fails leaves the file as it was.
func CutJob(ctx context.Context, ffmpeg, jobDir string, start, end float64) (from, length float64, cut bool) {
	matches, _ := filepath.Glob(filepath.Join(jobDir, "*.mp3"))
	if len(matches) != 1 {
		return 0, 0, false
	}
	file := matches[0]
	produced := ProducedSeconds(ctx, ffmpeg, file)
	from, length, ok := trim.ExactCut(start, end, produced)
	if !ok {
		return 0, 0, false
	}
	if err := CutFile(ctx, ffmpeg, file, from, length); err != nil {
		return 0, 0, false
	}
	return from, length, true
}
