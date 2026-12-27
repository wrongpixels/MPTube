package trim

import "math"

// ExactCut says where a file a section produced has to be cut again, or ok=false when it is the range
// that was asked for.
//
// `--download-sections` snaps the beginning back to the stream's fragment boundary and leaves the end on
// the mark, so the file is longer than the range asked for: measured on ywEQex6PMW4 on 2026-12-27,
// asking 0:30-0:45 gave a 24.99 s file covering 0:20.02-0:45.01 and 0:32-0:41 gave 10.99 s from 0:30.02 —
// the end exact in both, the start early. The length is what gives the real start away: end - produced.
// `--force-keyframes-at-cuts` does not fix it (ffmpeg exits with code 3436169992), so the cut is made
// afterwards, on the mp3, with `-c copy`.
func ExactCut(start, end, producedSeconds float64) (from, length float64, ok bool) {
	asked := end - start
	if asked <= 0 || producedSeconds <= 0 {
		return 0, 0, false
	}
	// A file that is already the range asked for — within the one frame an mp3 cut can lose — needs nothing.
	if producedSeconds <= asked+0.75 {
		return 0, 0, false
	}
	snappedStart := end - producedSeconds
	// A file longer than the end it was told about means the end moved too, so the length says nothing
	// about where the beginning is: leave it as sent rather than cut the wrong audio out of it.
	if snappedStart < 0 {
		return 0, 0, false
	}
	from = start - snappedStart
	if from <= 0 {
		return 0, 0, false
	}
	length = math.Min(asked, producedSeconds-from)
	if length <= 0.5 {
		return 0, 0, false
	}
	// Three decimals: ffmpeg is told milliseconds and a float's noise is not a fact about the audio.
	return round3(from), round3(length), true
}

func round3(value float64) float64 { return math.Round(value*1000) / 1000 }
