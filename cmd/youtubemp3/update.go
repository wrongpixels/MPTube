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

// checkUpdate asks GitHub for the newest release. quiet is the check nobody asked for: it says nothing
// when there is no update, and nothing when there is no network either.
func (a *App) checkUpdate(quiet bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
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
	lang := a.currentLang()
	if !a.askUpdate(i18n.Format(lang, "update.ask", "v"+version)) {
		return
	}
	dir, err := apppaths.UpdatesDir()
	if err != nil {
		return
	}
	diaglog.Event("update", "downloading %s", exe.Name)
	a.ui(func() { a.noteStatus(a.t("update.loading")) })
	sumsText, err := fetchSums(ctx, client, sums.URL)
	if err != nil {
		a.failUpdate(i18n.Format(lang, "update.error", err.Error()))
		return
	}
	dest := filepath.Join(dir, exe.Name)
	if err := update.Fetch(ctx, client, exe.URL, dest, exe.Size, nil); err != nil {
		a.failUpdate(i18n.Format(lang, "update.error", err.Error()))
		return
	}
	if err := update.Verify(dest, exe.Name, update.ParseSums(sumsText)); err != nil {
		_ = os.Remove(dest)
		a.failUpdate(i18n.Format(lang, "update.error", err.Error()))
		return
	}
	if err := update.Swap(running, dest); err != nil {
		a.failUpdate(i18n.Format(lang, "update.error", err.Error()))
		return
	}
	diaglog.Event("update", "installed %s, restarting", version)
	a.ui(func() { a.noteStatus(i18n.Format(lang, "update.ready", "v"+version)) })
	time.Sleep(1200 * time.Millisecond)
	cmd := exec.Command(running)
	if err := cmd.Start(); err != nil {
		return
	}
	a.ui(func() {
		if a.mw != nil {
			_ = a.mw.Close()
		}
	})
}

func (a *App) currentLang() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lang
}

// askUpdate is the one question an update asks, on the window's own thread.
func (a *App) askUpdate(question string) bool {
	answer := make(chan bool, 1)
	a.ui(func() {
		var owner walk.Form
		if a.mw != nil {
			owner = a.mw
		}
		answer <- walk.MsgBox(owner, appName, question, walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) == walk.DlgCmdYes
	})
	return <-answer
}

func (a *App) failUpdate(message string) {
	diaglog.Event("update", "failed: %s", strings.ReplaceAll(message, "\n", " "))
	// `fail` puts its own box on the window's thread; wrapping it in `ui` would wait on that same thread.
	a.fail(message)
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
