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
	return downloadArgs(t, outputTemplate, videoURL, "", "")
}

func DownloadArgsFromInfo(t Tools, infoJSON, outputTemplate string) []string {
	return downloadArgs(t, outputTemplate, "", infoJSON, "")
}

// DownloadArgsRange is DownloadArgs plus a trim. The section is yt-dlp's own
// "*H:MM:SS-H:MM:SS" form. An empty section downloads the whole audio.
func DownloadArgsRange(t Tools, videoURL, outputTemplate, section string) []string {
	return downloadArgs(t, outputTemplate, videoURL, "", section)
}

func downloadArgs(t Tools, outputTemplate, videoURL, infoJSON, section string) []string {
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
	if strings.TrimSpace(section) != "" {
		args = append(args, "--download-sections", section)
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

func PreviewURLArgs(t Tools, videoURL string) []string {
	args := []string{
		"--ignore-config",
		"--no-playlist",
		"--no-warnings",
		// 18 is the muxed 360 file. The fallbacks stay one file too: a split video+audio pair cannot play in one element.
		"-f", "18/b[height<=360][ext=mp4]/b[ext=mp4]/b",
		"-g",
	}
	args = append(args, jsRuntimeArgs(t)...)
	args = append(args, "--", videoURL)
	return args
}

// FirstURL is the first http address in a yt-dlp -g printout. Progress and
// warnings are ignored.
func FirstURL(text string) string {
	found, _ := OneURL(text)
	if found != "" {
		return found
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "https://") || strings.HasPrefix(line, "http://") {
			return line
		}
	}
	return ""
}

// OneURL is that address only when the printout has a single one. Two lines
// means the format was split, and one element cannot play both.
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

func jsRuntimeArgs(t Tools) []string {
	if strings.TrimSpace(t.Deno) == "" {
		return nil
	}
	return []string{"--js-runtimes", "deno:" + t.Deno}
}

func OutputTemplate(tempDir, sanitizedBase string) string {
	return filepath.Join(tempDir, sanitizedBase+".%(ext)s")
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
