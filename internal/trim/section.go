// Package trim turns a chosen start and end into the one flag yt-dlp understands.
package trim

import "fmt"

// Section is yt-dlp's --download-sections value, "*H:MM:SS-H:MM:SS".
// A range that is the whole file, empty, or backwards is not a cut.
func Section(start, end, duration int) (string, bool) {
	if duration < 2 || start < 0 || end <= start || end > duration {
		return "", false
	}
	if start == 0 && end == duration {
		return "", false
	}
	return fmt.Sprintf("*%s-%s", stamp(start), stamp(end)), true
}

func stamp(total int) string {
	if total < 0 {
		total = 0
	}
	return fmt.Sprintf("%d:%02d:%02d", total/3600, (total%3600)/60, total%60)
}
