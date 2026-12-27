//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/lxn/walk"
	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"

	"youtubemp3/internal/download"
	"youtubemp3/internal/i18n"
	"youtubemp3/internal/metadata"
	"youtubemp3/internal/previewhost"
	"youtubemp3/internal/trim"
)

const trimHostH = 430

func (a *App) stopTrim() {
	a.mu.Lock()
	stop := a.trimStop
	a.trimStop = nil
	page := a.trimPage
	a.trimPage = nil
	a.mu.Unlock()
	if stop != nil {
		close(stop)
	}
	if page != nil {
		page.Close()
	}
}

func (a *App) beginTrim() chan struct{} {
	a.stopTrim()
	stop := make(chan struct{})
	a.mu.Lock()
	a.trimStop = stop
	a.mu.Unlock()
	return stop
}

func (a *App) setTrimOpen(on bool) {
	if a.trimHost == nil {
		return
	}
	if !on {
		a.stopTrim()
		_ = a.trimHost.SetMinMaxSize(walk.Size{}, walk.Size{Width: 0, Height: 0})
		a.trimHost.SetVisible(false)
		if a.chromium != nil {
			_ = a.chromium.Hide()
		}
	} else {
		_ = a.trimHost.SetMinMaxSize(walk.Size{Height: trimHostH}, walk.Size{Height: trimHostH})
		a.trimHost.SetVisible(true)
		if a.mw != nil {
			b := a.mw.Bounds()
			if b.Height < winH+trimHostH {
				_ = a.mw.SetBounds(walk.Rectangle{X: b.X, Y: b.Y, Width: b.Width, Height: winH + trimHostH})
			}
		}
	}
	if a.mw != nil {
		a.mw.RequestLayout()
	}
	if on && a.chromium != nil {
		a.chromium.Resize()
		_ = a.chromium.Show()
	}
}

func (a *App) ensureTrimView() error {
	if a.chromium != nil {
		return nil
	}
	if a.trimHost == nil {
		return fmt.Errorf("trim host")
	}
	ver, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	if err != nil || ver == "" {
		return fmt.Errorf("webview2 runtime is not installed")
	}
	c := edge.NewChromium()
	c.SetErrorCallback(func(error) {})
	c.DataPath = filepath.Join(os.Getenv("LOCALAPPDATA"), "YouTubeMP3Saver", "webview")
	if !c.Embed(uintptr(a.trimHost.Handle())) {
		return fmt.Errorf("webview2")
	}
	a.chromium = c
	a.trimHost.SizeChanged().Attach(func() { c.Resize() })
	return nil
}

func (a *App) trimEnabled() bool {
	return a.downloadEnabled() && a.seconds > 1
}

func (a *App) onTrim() {
	if !a.trimEnabled() {
		return
	}
	fetched, ok := a.gate.Snapshot()
	if !ok || a.seconds < 2 {
		return
	}
	if err := a.ensureTrimView(); err != nil {
		a.noteStatus(a.t("trim.failed"))
		return
	}
	stop := a.beginTrim()
	seconds := a.seconds
	lang := a.lang
	videoURL := fetched.SourceURL
	dark := a.current.Theme == "dark"
	page, err := previewhost.Start(seconds, previewhost.Labels{
		Title:   i18n.T(lang, "trim"),
		Hint:    i18n.T(lang, "trim.hint"),
		Reading: i18n.T(lang, "trim.reading"),
		Play:    i18n.T(lang, "trim.play"),
		Pause:   i18n.T(lang, "trim.pause"),
		Start:   i18n.T(lang, "trim.start"),
		End:     i18n.T(lang, "trim.end"),
		Use:     i18n.T(lang, "trim.use"),
		Whole:   i18n.T(lang, "trim.whole"),
		Dark:    dark,
	})
	if err != nil {
		a.noteStatus(a.t("trim.failed"))
		return
	}
	a.mu.Lock()
	a.trimPage = page
	a.mu.Unlock()
	a.setTrimOpen(true)
	a.chromium.Navigate(page.URL())
	a.chromium.Resize()
	_ = a.chromium.Show()

	go a.fillTrim(stop, page, videoURL, seconds)
	go a.awaitTrim(stop, page, seconds, lang, videoURL)
}

func (a *App) fillTrim(stop chan struct{}, page *previewhost.Server, videoURL string, seconds int) {
	tp, err := a.ensureTools()
	if err != nil {
		page.SetWave(nil, true)
		return
	}
	dt := download.Tools{Ytdlp: tp.Ytdlp, FFmpegDir: tp.FFmpegDir, Deno: tp.Deno}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-stop
		cancel()
	}()
	if media, err := download.DirectURL(ctx, dt, download.MediaURLArgs(dt, videoURL)); err == nil {
		page.SetMedia(media)
	}
	audio, err := download.DirectURL(ctx, dt, download.AudioURLArgs(dt, videoURL))
	if err != nil {
		page.SetWave(nil, true)
		return
	}
	if err := previewhost.RunWave(ctx, tp.FFmpeg, audio, previewhost.PerColumn(seconds), func(cols []float32, done bool) {
		select {
		case <-stop:
			return
		default:
		}
		page.SetWave(cols, done)
	}); err != nil {
		page.FinishWave()
	}
}

func (a *App) awaitTrim(stop chan struct{}, page *previewhost.Server, seconds int, lang, videoURL string) {
	choice, err := page.Wait(stop)
	if err != nil {
		return
	}
	a.ui(func() {
		current, ok := a.gate.Snapshot()
		if !ok || current.SourceURL != videoURL || a.seconds != seconds {
			return
		}
		if choice.Whole || choice.End <= choice.Start {
			a.clipOn = false
			a.noteStatus(i18n.T(lang, "trim.whole"))
			return
		}
		section, ok := trim.Section(choice.Start, choice.End, seconds)
		if !ok {
			a.clipOn = false
			a.noteStatus(i18n.T(lang, "trim.whole"))
			return
		}
		a.clipOn = true
		a.clipStart = choice.Start
		a.clipEnd = choice.End
		_ = section
		a.noteStatus(i18n.Format(lang, "trim.kept", metadata.FormatDuration(float64(choice.Start)), metadata.FormatDuration(float64(choice.End))))
	})
}
