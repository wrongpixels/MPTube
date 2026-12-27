package download

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// clearJobDir empties the folder a failed attempt wrote into, so the next attempt is a fair one.
//
// yt-dlp finds the half file the failure left behind and answers "has already been downloaded": it skips
// the download and dies converting that fragment — `ERROR: Postprocessing: WARNING: unable to obtain file
// audio codec with ffprobe`, exit 1, in about three seconds. A retry in the same folder therefore never
// downloads anything. Only a `job-<nanos>-<pid>` folder is emptied, so a wrong template cannot wipe a real
// directory; the folder itself is kept.
func clearJobDir(outputTemplate string) {
	dir := filepath.Dir(outputTemplate)
	if !strings.HasPrefix(filepath.Base(dir), "job-") {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		_ = os.RemoveAll(filepath.Join(dir, entry.Name()))
	}
	// The failed attempt's ffmpeg is still closing its handles on Windows.
	time.Sleep(600 * time.Millisecond)
}
