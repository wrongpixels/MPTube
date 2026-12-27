package previewhost

// Columns turns a stream of mono samples into one peak per group.
// The value is the loudest sample in that group, from 0 to 1.
// A short tail still becomes a column, so the end of the file is not dropped.
func Columns(samples []float32, perColumn int) []float32 {
	if perColumn < 1 {
		perColumn = 1
	}
	if len(samples) == 0 {
		return nil
	}
	n := (len(samples) + perColumn - 1) / perColumn
	out := make([]float32, n)
	for i := 0; i < n; i++ {
		from := i * perColumn
		to := from + perColumn
		if to > len(samples) {
			to = len(samples)
		}
		var max float32
		for _, s := range samples[from:to] {
			if s < 0 {
				s = -s
			}
			if s > max {
				max = s
			}
		}
		if max > 1 {
			max = 1
		}
		out[i] = max
	}
	return out
}
