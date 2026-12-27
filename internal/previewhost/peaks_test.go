package previewhost

import "testing"

func TestColumns(t *testing.T) {
	got := Columns([]float32{0, -0.5, 0.2, 0.1}, 2)
	if len(got) != 2 || got[0] != 0.5 || got[1] != 0.2 {
		t.Fatalf("%v", got)
	}
	if Columns(nil, 10) != nil {
		t.Fatal("empty")
	}
	tail := Columns([]float32{0.25}, 10)
	if len(tail) != 1 || tail[0] != 0.25 {
		t.Fatalf("tail %v", tail)
	}
}
