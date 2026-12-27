// Package previewhost serves the trim page inside the MPTube window.
// The page never sees the upstream media address.
package previewhost

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"math"
	"net"
	"net/http"
	"sync"
	"time"
)

//go:embed page.html
var pageHTML string

// Labels are the words the page draws.
type Labels struct {
	Title   string
	Hint    string
	Reading string
	Play    string
	Pause   string
	Start   string
	End     string
	Use     string
	Whole   string
	Dark    bool
}

// Choice is what the page posts. Whole means the download is not trimmed.
type Choice struct {
	Start int  `json:"start"`
	End   int  `json:"end"`
	Whole bool `json:"whole"`
}

// Server serves one trim page, proxies one media address, and holds the wave.
type Server struct {
	url    string
	ln     net.Listener
	http   *http.Server
	done   chan Choice
	mu     sync.RWMutex
	media  string
	cols   []float32
	wave   bool
	client *http.Client
}

// Start listens on 127.0.0.1. seconds is the video length.
func Start(seconds int, labels Labels) (*Server, error) {
	if seconds < 1 {
		seconds = 1
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &Server{
		url:    "http://" + ln.Addr().String() + "/",
		ln:     ln,
		done:   make(chan Choice, 1),
		client: &http.Client{Timeout: 0},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.page(seconds, labels))
	mux.HandleFunc("/media", s.mediaProxy)
	mux.HandleFunc("/peaks", s.peaks)
	mux.HandleFunc("/choose", s.choose)
	s.http = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = s.http.Serve(ln) }()
	return s, nil
}

// URL is the page address.
func (s *Server) URL() string { return s.url }

// SetMedia is the upstream address /media will stream.
func (s *Server) SetMedia(raw string) {
	s.mu.Lock()
	s.media = raw
	s.mu.Unlock()
}

// SetWave replaces the peaks read so far. done means the file has been read to the end.
func (s *Server) SetWave(cols []float32, done bool) {
	s.mu.Lock()
	s.cols = append([]float32(nil), cols...)
	s.wave = done
	s.mu.Unlock()
}

// FinishWave marks the read complete without throwing away peaks already stored.
func (s *Server) FinishWave() {
	s.mu.Lock()
	s.wave = true
	s.mu.Unlock()
}

func (s *Server) page(seconds int, labels Labels) http.HandlerFunc {
	play, _ := json.Marshal(labels.Play)
	pause, _ := json.Marshal(labels.Pause)
	hint, _ := json.Marshal(labels.Hint)
	reading, _ := json.Marshal(labels.Reading)
	page, text, muted, field, rail, head, scheme := "#f3f4f6", "#1f242e", "#6b7280", "#ffffff", "rgba(0,0,0,.15)", "#111", "light"
	if labels.Dark {
		page, text, muted, field, rail, head, scheme = "#0f0f0f", "#f1f1f1", "#aaaaaa", "#272727", "rgba(255,255,255,.2)", "#fff", "dark"
	}
	data := struct {
		Labels
		Seconds     int
		Page        string
		Text        string
		Muted       string
		Field       string
		Rail        string
		Head        string
		Scheme      string
		PlayJSON    template.JS
		PauseJSON   template.JS
		HintJSON    template.JS
		ReadingJSON template.JS
	}{
		Labels: labels, Seconds: seconds, Page: page, Text: text, Muted: muted, Field: field, Rail: rail, Head: head, Scheme: scheme,
		PlayJSON: template.JS(play), PauseJSON: template.JS(pause), HintJSON: template.JS(hint), ReadingJSON: template.JS(reading),
	}
	tpl := template.Must(template.New("page").Parse(pageHTML))
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, data); err != nil {
		return func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "page", http.StatusInternalServerError)
		}
	}
	body := buf.Bytes()
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("content-type", "text/html; charset=utf-8")
		_, _ = w.Write(body)
	}
}

func (s *Server) peaks(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	cols := append([]float32(nil), s.cols...)
	done := s.wave
	media := s.media != ""
	s.mu.RUnlock()
	w.Header().Set("content-type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Cols  []float32 `json:"cols"`
		Done  bool      `json:"done"`
		Media bool      `json:"media"`
	}{cols, done, media})
}

func (s *Server) mediaProxy(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	raw := s.media
	s.mu.RUnlock()
	if raw == "" {
		http.Error(w, "waiting", http.StatusServiceUnavailable)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, raw, nil)
	if err != nil {
		http.Error(w, "bad address", http.StatusBadGateway)
		return
	}
	if ua := r.Header.Get("user-agent"); ua != "" {
		req.Header.Set("user-agent", ua)
	}
	req.Header.Set("referer", "https://www.youtube.com/")
	if rng := r.Header.Get("range"); rng != "" {
		req.Header.Set("range", rng)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		http.Error(w, "upstream", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	for _, key := range []string{"content-type", "content-length", "content-range", "accept-ranges"} {
		if value := resp.Header.Get(key); value != "" {
			w.Header().Set(key, value)
		}
	}
	if w.Header().Get("content-type") == "" {
		w.Header().Set("content-type", "video/mp4")
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (s *Server) choose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	var choice Choice
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&choice); err != nil {
		http.Error(w, "bad cut", http.StatusBadRequest)
		return
	}
	select {
	case s.done <- choice:
	default:
	}
	w.WriteHeader(http.StatusNoContent)
}

// Wait blocks until the page posts a choice or stop is closed.
func (s *Server) Wait(stop <-chan struct{}) (Choice, error) {
	select {
	case choice := <-s.done:
		return choice, nil
	case <-stop:
		return Choice{}, fmt.Errorf("closed")
	}
}

// Close stops the listener.
func (s *Server) Close() {
	if s.http != nil {
		_ = s.http.Close()
	}
}

// ReadPeaks reads ffmpeg's f32le stream. Every perColumn samples become one peak.
// on is called as the file is read, then once with done=true.
func ReadPeaks(r io.Reader, perColumn int, on func(cols []float32, done bool)) error {
	if perColumn < 1 {
		perColumn = 1
	}
	var cols []float32
	buf := make([]byte, perColumn*4)
	for {
		_, err := io.ReadFull(r, buf)
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		}
		if err != nil {
			return err
		}
		samples := make([]float32, perColumn)
		for i := 0; i < perColumn; i++ {
			samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(buf[i*4 : (i+1)*4]))
		}
		cols = append(cols, Columns(samples, perColumn)...)
		if on != nil {
			on(cols, false)
		}
	}
	if on != nil {
		on(cols, true)
	}
	return nil
}
