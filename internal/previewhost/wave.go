package previewhost

import (
	"context"
	"os/exec"
)

// WaveArgs asks ffmpeg to write mono 10 Hz float samples of the whole audio to stdout.
// Ten samples are one second, which is one column of the wave.
func WaveArgs(audioURL string) []string {
	return []string{
		"-hide_banner", "-loglevel", "error", "-nostdin",
		"-headers", "Referer: https://www.youtube.com/\r\nUser-Agent: Mozilla/5.0\r\n",
		"-i", audioURL,
		"-vn", "-ac", "1", "-ar", "10",
		"-f", "f32le", "pipe:1",
	}
}

// RunWave reads the audio and reports peaks as they arrive. It does not play anything.
func RunWave(ctx context.Context, ffmpeg, audioURL string, on func(cols []float32, done bool)) error {
	cmd := exec.CommandContext(ctx, ffmpeg, WaveArgs(audioURL)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return err
	}
	readErr := ReadPeaks(stdout, 10, on)
	waitErr := cmd.Wait()
	if readErr != nil {
		return readErr
	}
	return waitErr
}
