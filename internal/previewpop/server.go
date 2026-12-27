// Package previewpop is the small local page that plays the muxed 360 file
// while a cut is chosen. The page never sees the upstream address.
package previewpop

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

//go:embed page.html
var pageHTML string

// Labels are the words the page draws. They come from the app's own catalog.
type Labels struct {
	Title  string
	Hint   string
	Play   string
	Pause  string
	Start  string
	End    string
	Use    string
	Whole  string
	Failed string
}

// Choice is what the page posts. Whole means the download is not trimmed.
type Choice struct {
	Start   int  `json:"start"`
	End     int  `json:"end"`
	Whole   bool `json:"whole"`
	Abandon bool `json:"abandon"`
}

// Server serves one page and proxies one media address.
type Server struct {
	url    string
	ln     net.Listener
	http   *http.Server
	done   chan Choice
	mu     sync.RWMutex
	media  string
	client *http.Client
}

// Start listens on 127.0.0.1 and serves the trim page. seconds is the video length.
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
	mux.HandleFunc("/choose", s.choose)
	s.http = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = s.http.Serve(ln) }()
	return s, nil
}

// URL is the page address a browser should open.
func (s *Server) URL() string { return s.url }

// SetMedia is the upstream address /media will stream. Empty until yt-dlp answers.
func (s *Server) SetMedia(raw string) {
	s.mu.Lock()
	s.media = raw
	s.mu.Unlock()
}

func (s *Server) page(seconds int, labels Labels) http.HandlerFunc {
	play, _ := json.Marshal(labels.Play)
	pause, _ := json.Marshal(labels.Pause)
	failed, _ := json.Marshal(labels.Failed)
	data := struct {
		Labels
		Seconds    int
		PlayJSON   template.JS
		PauseJSON  template.JS
		FailedJSON template.JS
	}{labels, seconds, template.JS(play), template.JS(pause), template.JS(failed)}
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

// Wait blocks until the page posts a choice or ctx ends.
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
