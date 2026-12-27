//go:build windows

package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/lxn/walk"

	"youtubemp3/internal/apppaths"
	"youtubemp3/internal/diaglog"
	"youtubemp3/internal/i18n"
	"youtubemp3/internal/tools"
	"youtubemp3/internal/update"
)

// updateDelay is how long after the window appears the quiet check runs: the app should be usable first.
const updateDelay = 6 * time.Second

type updateStage int

const (
	updateStageIdle updateStage = iota
	updateStageAvailable
	updateStageDownloading
	updateStageReady
)

// pendingUpdate is the release the bar is offering, kept from the check so its button can act on it.
type pendingUpdate struct {
	version string
	exe     update.Asset
	sums    update.Asset
}

// setUpdates deletes the exe a previous update set aside, and starts the quiet check.
func (a *App) setUpdates() {
	running, err := os.Executable()
	if err != nil {
		return
	}
	update.CleanupStale(running)
	go func() {
		time.Sleep(updateDelay)
		// The launch check is the quiet one: it says nothing unless there is an update to install.
		a.checkUpdate(true)
	}()
}

func (a *App) onCheckUpdate() {
	go a.checkUpdate(false)
}

// onBannerAction is the one button the update bar has: install what is offered, or restart into it.
func (a *App) onBannerAction() {
	a.updateMu.Lock()
	stage := a.updateStage
	pending := a.pendingUpdate
	a.updateMu.Unlock()
	switch stage {
	case updateStageAvailable:
		go a.runUpdate(pending)
	case updateStageReady:
		a.relaunch()
	}
}

// checkUpdate asks GitHub for the newest release. quiet is the check nobody asked for: it says nothing
// when there is no update, and nothing when there is no network either.
//
// A release that is newer is offered in the bar under the header, with its version in words and a button
// — never a message box, which has to be answered before anything else can be done.
func (a *App) checkUpdate(quiet bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	running, err := os.Executable()
	if err != nil {
		return
	}
	if !update.Writable(running) {
		if !quiet {
			a.ui(func() { a.noteStatus(a.t("update.local")) })
		}
		return
	}
	client := tools.NewHTTPClient()
	client.Timeout = 2 * time.Minute
	release, err := update.Latest(ctx, client, update.APIBase, update.Repo)
	if err != nil {
		diaglog.Event("update", "check failed: %s", err.Error())
		if !quiet {
			a.ui(func() { a.noteStatus(a.t("update.failed")) })
		}
		return
	}
	if !update.Newer(appVersion, release.Tag) {
		diaglog.Event("update", "newest is %s, running %s", release.Tag, appVersion)
		if !quiet {
			a.ui(func() { a.noteStatus(a.t("update.latest")) })
		}
		return
	}
	version := strings.TrimPrefix(strings.TrimSpace(release.Tag), "v")
	exe, sums, ok := update.Pick(release, version)
	if !ok {
		diaglog.Event("update", "release %s has no installable exe", release.Tag)
		if !quiet {
			a.ui(func() { a.noteStatus(a.t("update.failed")) })
		}
		return
	}
	diaglog.Event("update", "offering %s", version)
	a.updateMu.Lock()
	wasIdle := a.updateStage == updateStageIdle
	a.pendingUpdate = pendingUpdate{version: version, exe: exe, sums: sums}
	if wasIdle {
		a.updateStage = updateStageAvailable
	}
	a.updateMu.Unlock()
	if wasIdle {
		a.showUpdateBar()
	}
}

// runUpdate downloads the offered release, checks it against the release's `SHA256SUMS.txt` and puts it
// in place. Nothing else in the window has to stop: the bar carries the whole conversation.
func (a *App) runUpdate(pending pendingUpdate) {
	a.updateMu.Lock()
	if a.updateStage != updateStageAvailable {
		a.updateMu.Unlock()
		return
	}
	a.updateStage = updateStageDownloading
	a.updatePercent = 0
	a.updateMu.Unlock()
	a.showUpdateBar()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	client := tools.NewHTTPClient()
	client.Timeout = 5 * time.Minute
	fail := func(err error) {
		diaglog.Event("update", "failed: %s", strings.ReplaceAll(err.Error(), "\n", " "))
		a.updateMu.Lock()
		a.updateStage = updateStageIdle
		a.updateMu.Unlock()
		a.showUpdateBar()
		a.fail(i18n.Format(a.currentLang(), "update.error", err.Error()))
	}
	sumsText, err := fetchSums(ctx, client, pending.sums.URL)
	if err != nil {
		fail(err)
		return
	}
	dir, err := apppaths.UpdatesDir()
	if err != nil {
		fail(err)
		return
	}
	dest := filepath.Join(dir, pending.exe.Name)
	last := -1
	if err := update.Fetch(ctx, client, pending.exe.URL, dest, pending.exe.Size, func(pct int) {
		if pct == last {
			return
		}
		last = pct
		a.updateMu.Lock()
		a.updatePercent = pct
		a.updateMu.Unlock()
		a.showUpdateBar()
	}); err != nil {
		fail(err)
		return
	}
	if err := update.Verify(dest, pending.exe.Name, update.ParseSums(sumsText)); err != nil {
		_ = os.Remove(dest)
		fail(err)
		return
	}
	running, err := os.Executable()
	if err != nil {
		fail(err)
		return
	}
	if err := update.Swap(running, dest); err != nil {
		fail(err)
		return
	}
	diaglog.Event("update", "installed %s", pending.version)
	a.updateMu.Lock()
	a.updateStage = updateStageReady
	a.updateMu.Unlock()
	a.showUpdateBar()
}

// relaunch starts the exe that is now on disk and closes this copy.
func (a *App) relaunch() {
	running, err := os.Executable()
	if err != nil {
		return
	}
	if err := exec.Command(running).Start(); err != nil {
		a.fail(i18n.Format(a.currentLang(), "update.error", err.Error()))
		return
	}
	a.ui(func() {
		if a.mw != nil {
			_ = a.mw.Close()
		}
	})
}

// showUpdateBar paints the bar from the current stage, and grows the window once if the bar would push
// the rest of it out of sight.
func (a *App) showUpdateBar() {
	a.updateMu.Lock()
	stage := a.updateStage
	pending := a.pendingUpdate
	percent := a.updatePercent
	a.updateMu.Unlock()
	lang := a.currentLang()
	a.ui(func() {
		if a.bannerBox == nil {
			return
		}
		if stage == updateStageIdle {
			a.bannerBox.SetVisible(false)
			if a.bannerGrew && a.mw != nil {
				if b := a.mw.Bounds(); b.Height > winH {
					_ = a.mw.SetBounds(walk.Rectangle{X: b.X, Y: b.Y, Width: b.Width, Height: winH})
				}
				a.bannerGrew = false
			}
			a.mw.RequestLayout()
			return
		}
		label, action := "", ""
		enabled := true
		switch stage {
		case updateStageAvailable:
			label = i18n.Format(lang, "update.available", "v"+pending.version)
			action = i18n.T(lang, "update.install")
		case updateStageDownloading:
			label = i18n.Format(lang, "update.downloading", "v"+pending.version, percent)
			action = i18n.T(lang, "update.installing")
			enabled = false
		case updateStageReady:
			label = i18n.Format(lang, "update.ready", "v"+pending.version)
			action = i18n.T(lang, "update.restart")
		}
		_ = a.bannerLabel.SetText(label)
		a.bannerSB.text = action
		a.bannerSB.canClick = func() bool { return enabled }
		a.bannerSB.invalidate()
		a.bannerBox.SetVisible(true)
		if !a.bannerGrew && a.mw != nil {
			if b := a.mw.Bounds(); b.Height < winH+bannerH {
				_ = a.mw.SetBounds(walk.Rectangle{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height + bannerH})
				a.bannerGrew = true
			}
		}
		a.mw.RequestLayout()
	})
}

func (a *App) currentLang() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lang
}

// fetchSums reads the release's `SHA256SUMS.txt`.
func fetchSums(ctx context.Context, client *http.Client, rawURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("user-agent", "MPTube")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the checksums answered %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	return string(body), nil
}
