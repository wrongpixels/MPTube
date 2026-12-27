package previewhost

import (
	"context"
	"os/exec"
	"strconv"
)

// WaveRate is the rate ffmpeg writes mono float samples at.
//
// Ten hertz — the first shape of this — draws a flat line: audio has no energy under 5 Hz, so a 10 Hz
// sample of music is a hundred times smaller than the peak it came from (0.007 where the peak is 0.5,
// measured on a three-minute window of a two-hour video). 2 kHz keeps the peak of every half millisecond
// and is 0.976 of the columns made from 8 kHz samples.
const WaveRate = 2000

// WaveColumns is how many peaks the page is given, whatever the length of the video: one bar per
// column across the width of the track.
const WaveColumns = 300

// PerColumn is the samples ffmpeg has to give for one column of a video this long.
func PerColumn(seconds int) int {
	if seconds < 1 {
		return 1
	}
	per := (WaveRate * seconds) / WaveColumns
	if per < 1 {
		return 1
	}
	return per
}

// WaveArgs asks ffmpeg to write mono float samples of the whole audio to stdout.
func WaveArgs(audioURL string) []string {
	return []string{
		"-hide_banner", "-loglevel", "error", "-nostdin",
		"-headers", "Referer: https://www.youtube.com/\r\nUser-Agent: Mozilla/5.0\r\n",
		"-i", audioURL,
		"-vn", "-ac", "1", "-ar", strconv.Itoa(WaveRate),
		"-f", "f32le", "pipe:1",
	}
}

// RunWave reads the audio and reports peaks as they arrive. It does not play anything.
func RunWave(ctx context.Context, ffmpeg, audioURL string, perColumn int, on func(cols []float32, done bool)) error {
	cmd := exec.CommandContext(ctx, ffmpeg, WaveArgs(audioURL)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return err
	}
	readErr := ReadPeaks(stdout, perColumn, on)
	waitErr := cmd.Wait()
	if readErr != nil {
		return readErr
	}
	return waitErr
}
