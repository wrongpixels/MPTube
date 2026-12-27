package previewhost

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPageMediaAndChoice(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "data")
	}))
	defer upstream.Close()

	s, err := Start(125, Labels{Title: "Cut", Hint: "The wave is the file", Reading: "Reading the audio", Play: "Play", Pause: "Pause", Start: "Start", End: "End", Use: "Use this cut", Whole: "Whole file"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.SetMedia(upstream.URL)
	s.SetWave([]float32{0.5}, false)

	page, err := http.Get(s.URL())
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(page.Body)
	_ = page.Body.Close()
	if !strings.Contains(string(body), "Reading the audio") || !strings.Contains(string(body), "125") {
		t.Fatalf("page missing the cut")
	}

	peaks, err := http.Get(s.URL() + "peaks")
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Cols  []float32 `json:"cols"`
		Done  bool      `json:"done"`
		Media bool      `json:"media"`
	}
	if err := json.NewDecoder(peaks.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	_ = peaks.Body.Close()
	if !got.Media || got.Done || len(got.Cols) != 1 || got.Cols[0] != 0.5 {
		t.Fatalf("%+v", got)
	}

	media, err := http.Get(s.URL() + "media")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(media.Body)
	_ = media.Body.Close()
	if string(raw) != "data" {
		t.Fatalf("media %q", raw)
	}

	resp, err := http.Post(s.URL()+"choose", "application/json", strings.NewReader(`{"start":5,"end":20}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	choice, err := s.Wait(nil)
	if err != nil || choice.Start != 5 || choice.End != 20 || choice.Whole {
		t.Fatalf("%+v %v", choice, err)
	}
}

func TestReadPeaks(t *testing.T) {
	var buf bytes.Buffer
	for _, v := range []float32{0.2, -0.8} {
		_ = binary.Write(&buf, binary.LittleEndian, math.Float32bits(v))
	}
	var last []float32
	var done bool
	if err := ReadPeaks(&buf, 2, func(cols []float32, finished bool) {
		last = append([]float32(nil), cols...)
		done = finished
	}); err != nil {
		t.Fatal(err)
	}
	if !done || len(last) != 1 || last[0] < 0.79 || last[0] > 0.81 {
		t.Fatalf("%v done=%v", last, done)
	}
}
