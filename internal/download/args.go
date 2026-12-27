package download

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Tools holds resolved absolute paths to helper executables.
type Tools struct {
	Ytdlp     string
	FFmpegDir string
	Deno      string
}

func TitleArgs(t Tools, videoURL string) []string {
	args := []string{
		"--ignore-config",
		"--no-playlist",
		"--no-warnings",
		"--skip-download",
		"--print", "title",
	}
	args = append(args, jsRuntimeArgs(t)...)
	args = append(args, "--", videoURL)
	return args
}

func MetadataArgs(t Tools, videoURL string) []string {
	args := []string{
		"--ignore-config",
		"--no-playlist",
		"--no-warnings",
		"--dump-single-json",
	}
	args = append(args, jsRuntimeArgs(t)...)
	args = append(args, "--", videoURL)
	return args
}

func DownloadArgs(t Tools, videoURL, outputTemplate string) []string {
	return downloadArgs(t, outputTemplate, videoURL, "")
}

func DownloadArgsFromInfo(t Tools, infoJSON, outputTemplate string) []string {
	return downloadArgs(t, outputTemplate, "", infoJSON)
}

func downloadArgs(t Tools, outputTemplate, videoURL, infoJSON string) []string {
	args := []string{
		"--ignore-config",
		"--no-playlist",
		"--no-mtime",
		"--newline",
		"--progress",
		"--color", "never",
		"--progress-template", DownloadProgressTemplate,
		"--progress-template", PostprocessProgressTemplate,
		"--no-write-comments",
		"-f", "bestaudio/best",
		"-x",
		"--audio-format", "mp3",
		"--audio-quality", "0",
		"-o", outputTemplate,
	}
	if t.FFmpegDir != "" {
		args = append(args, "--ffmpeg-location", t.FFmpegDir)
	}
	if strings.TrimSpace(infoJSON) != "" {
		args = append(args, "--load-info-json", infoJSON)
	}
	args = append(args, jsRuntimeArgs(t)...)
	if strings.TrimSpace(videoURL) != "" {
		args = append(args, "--", videoURL)
	}
	return args
}

func jsRuntimeArgs(t Tools) []string {
	if strings.TrimSpace(t.Deno) == "" {
		return nil
	}
	return []string{"--js-runtimes", "deno:" + t.Deno}
}

func OutputTemplate(tempDir, sanitizedBase string) string {
	return filepath.Join(tempDir, sanitizedBase+".%(ext)s")
}

// SectionArgs inserts a yt-dlp trim before the URL separator.
// An empty section leaves the arguments unchanged.
func SectionArgs(args []string, section string) []string {
	section = strings.TrimSpace(section)
	if section == "" {
		return args
	}
	out := make([]string, 0, len(args)+2)
	inserted := false
	for _, arg := range args {
		if !inserted && arg == "--" {
			out = append(out, "--download-sections", section)
			inserted = true
		}
		out = append(out, arg)
	}
	if !inserted {
		out = append(out, "--download-sections", section)
	}
	return out
}

// MediaURLArgs prints the address of one muxed file at 360p or the best single file.
func MediaURLArgs(t Tools, videoURL string) []string {
	args := []string{
		"--ignore-config",
		"--no-playlist",
		"--no-warnings",
		"-f", "18/b[height<=360][ext=mp4]/b[ext=mp4]/b",
		"-g",
	}
	args = append(args, jsRuntimeArgs(t)...)
	args = append(args, "--", videoURL)
	return args
}

// AudioURLArgs prints the address of the best audio, for the waveform only.
func AudioURLArgs(t Tools, videoURL string) []string {
	args := []string{
		"--ignore-config",
		"--no-playlist",
		"--no-warnings",
		"-f", "bestaudio/best",
		"-g",
	}
	args = append(args, jsRuntimeArgs(t)...)
	args = append(args, "--", videoURL)
	return args
}

// OneURL is the only http address in a yt-dlp -g printout.
// Two addresses means the format was split, and one player cannot use both.
func OneURL(text string) (string, bool) {
	found := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "https://") && !strings.HasPrefix(line, "http://") {
			continue
		}
		if found != "" {
			return "", false
		}
		found = line
	}
	if found == "" {
		return "", false
	}
	return found, true
}

func ValidateArgv(argv []string) error {
	if len(argv) == 0 {
		return fmt.Errorf("empty command")
	}
	joined := strings.Join(argv, "\x00")
	if strings.Contains(joined, "\x00\x00") {
		return fmt.Errorf("empty argument")
	}
	return nil
}
