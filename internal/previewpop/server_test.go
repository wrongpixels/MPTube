package previewpop

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestPageAndChoice(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("range") != "" {
			w.Header().Set("content-range", "bytes 0-3/4")
			w.WriteHeader(http.StatusPartialContent)
		}
		_, _ = io.WriteString(w, "data")
	}))
	defer upstream.Close()

	s, err := Start(125, Labels{Title: "Cut", Hint: "Hear the cut", Play: "Play", Pause: "Pause", Start: "Start", End: "End", Use: "Use this cut", Whole: "Whole file"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.SetMedia(upstream.URL)

	page, err := http.Get(s.URL())
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(page.Body)
	_ = page.Body.Close()
	if !strings.Contains(string(body), "Hear the cut") || !regexp.MustCompile(`const duration =\s*125\s*;`).Match(body) {
		t.Fatalf("page missing the cut: %s", body)
	}

	media, err := http.Get(s.URL() + "media")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(media.Body)
	_ = media.Body.Close()
	if string(got) != "data" {
		t.Fatalf("media %q", got)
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
