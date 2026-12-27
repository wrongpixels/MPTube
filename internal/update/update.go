// Package update checks GitHub for a newer MPTube release and swaps the running exe for it.
//
// A release is one tag `v<appVersion>` with two assets: `MPTube-v<version>.exe` and `SHA256SUMS.txt`, which
// the release workflow writes from the same build (`.github/workflows/release.yml`). Nothing is installed:
// the exe is renamed aside, the new one takes its place, and the old one is deleted at the next start.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Repo is the public repository the releases live in.
const Repo = "wrongpixels/MPTube"

// APIBase is where the releases are asked about. A parameter of Latest rather than a constant in it, so a
// test can answer instead of GitHub.
const APIBase = "https://api.github.com"

// SumsName is the asset that carries the checksum of the exe.
const SumsName = "SHA256SUMS.txt"

// MaxInstallerBytes is the most an update may write to disk. The installer is a few MB; anything larger
// is not the release this app builds.
const MaxInstallerBytes = 128 << 20

// Asset is one file of a release.
type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

// Release is what the GitHub API says about the newest tag.
type Release struct {
	Tag    string  `json:"tag_name"`
	Body   string  `json:"body"`
	Assets []Asset `json:"assets"`
}

// ParseVersion reads "v1.2.3" or "1.2.3" into its three numbers.
func ParseVersion(text string) ([3]int, bool) {
	trimmed := strings.TrimPrefix(strings.TrimSpace(text), "v")
	if cut := strings.IndexAny(trimmed, "-+"); cut >= 0 {
		trimmed = trimmed[:cut]
	}
	parts := strings.Split(trimmed, ".")
	if len(parts) != 3 {
		return [3]int{}, false
	}
	var out [3]int
	for i, part := range parts {
		if part == "" {
			return [3]int{}, false
		}
		value, err := strconv.Atoi(part)
		if err != nil || value < 0 {
			return [3]int{}, false
		}
		out[i] = value
	}
	return out, true
}

// Newer says whether latest is a later version than current. Anything unreadable is not newer: asking a
// user to replace their app on the strength of a string nobody could parse is worse than not asking.
func Newer(current, latest string) bool {
	have, ok := ParseVersion(current)
	if !ok {
		return false
	}
	want, ok := ParseVersion(latest)
	if !ok {
		return false
	}
	for i := 0; i < 3; i++ {
		if want[i] != have[i] {
			return want[i] > have[i]
		}
	}
	return false
}

// AssetName is the exe a release of this version carries.
func AssetName(version string) string {
	return "MPTube-v" + strings.TrimPrefix(strings.TrimSpace(version), "v") + ".exe"
}

// Latest asks GitHub for the newest published release. Only an https apiBase is asked.
func Latest(ctx context.Context, client *http.Client, apiBase, repo string) (Release, error) {
	if !httpsURL(apiBase) {
		return Release{}, fmt.Errorf("refusing to ask %s", apiBase)
	}
	address := strings.TrimSuffix(apiBase, "/") + "/repos/" + repo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("accept", "application/vnd.github+json")
	req.Header.Set("user-agent", "MPTube")
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("github answered %s", resp.Status)
	}
	var release Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&release); err != nil {
		return Release{}, err
	}
	if strings.TrimSpace(release.Tag) == "" {
		return Release{}, errors.New("the release has no tag")
	}
	return release, nil
}

// Pick finds the exe for version and the checksums file. Both are required: an exe with nothing to check
// it against is not installed.
func Pick(release Release, version string) (exe Asset, sums Asset, ok bool) {
	want := AssetName(version)
	for _, asset := range release.Assets {
		switch asset.Name {
		case want:
			exe = asset
		case SumsName:
			sums = asset
		}
	}
	if exe.URL == "" || sums.URL == "" || !httpsURL(exe.URL) || !httpsURL(sums.URL) {
		return Asset{}, Asset{}, false
	}
	if exe.Size <= 0 || exe.Size > MaxInstallerBytes {
		return Asset{}, Asset{}, false
	}
	return exe, sums, true
}

func httpsURL(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Scheme == "https"
}

// ParseSums reads `SHA256SUMS.txt`: one "<hex>  <name>" per line, the shape sha256sum writes.
func ParseSums(text string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) != 2 || len(fields[0]) != 64 {
			continue
		}
		out[strings.TrimPrefix(fields[1], "*")] = strings.ToLower(fields[0])
	}
	return out
}

// Fetch writes url to dest, publishing the percentage as it goes when the total is known.
func Fetch(ctx context.Context, client *http.Client, rawURL, dest string, size int64, progress func(int)) error {
	if !httpsURL(rawURL) {
		return fmt.Errorf("refusing to download %s", rawURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("user-agent", "MPTube")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the download answered %s", resp.Status)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	part := dest + ".part"
	out, err := os.Create(part)
	if err != nil {
		return err
	}
	// The percentage is published when it changes, not on every read: it is for a person, and a few MB
	// is a few dozen updates, not a few hundred.
	var written int64
	var copyErr error
	buf := make([]byte, 64*1024)
	last := -1
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				copyErr = werr
				break
			}
			written += int64(n)
			if written > MaxInstallerBytes {
				break
			}
			if progress != nil && size > 0 {
				if pct := int(written * 100 / size); pct != last {
					progress(pct)
					last = pct
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			copyErr = rerr
			break
		}
	}
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(part)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(part)
		return closeErr
	}
	if written > MaxInstallerBytes {
		_ = os.Remove(part)
		return errors.New("the download is larger than an installer can be")
	}
	if size > 0 && written != size {
		_ = os.Remove(part)
		return fmt.Errorf("the download is %d bytes, not %d", written, size)
	}
	if progress != nil {
		progress(100)
	}
	return os.Rename(part, dest)
}

// SHA256 is the hex digest of a file.
func SHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// Verify checks a downloaded file against the checksums the release published.
func Verify(path, name string, sums map[string]string) error {
	want, ok := sums[name]
	if !ok {
		return fmt.Errorf("%s is not in %s", name, SumsName)
	}
	got, err := SHA256(path)
	if err != nil {
		return err
	}
	if !strings.EqualFold(got, want) {
		return fmt.Errorf("%s does not match its checksum (got %s, expected %s)", name, got, want)
	}
	return nil
}

// Swap puts downloaded where running is. The running exe cannot be overwritten while it runs, but it can
// be renamed; the old one is left as "<exe>.old" for CleanupStale to delete at the next start.
func Swap(running, downloaded string) error {
	if !filepath.IsAbs(running) || !filepath.IsAbs(downloaded) {
		return errors.New("both paths must be absolute")
	}
	old := running + ".old"
	_ = os.Remove(old)
	if err := os.Rename(running, old); err != nil {
		return fmt.Errorf("could not set the running exe aside: %w", err)
	}
	if err := os.Rename(downloaded, running); err != nil {
		// Put the app back exactly as it was: a failed update must not leave no app at all.
		_ = os.Rename(old, running)
		return fmt.Errorf("could not put the new exe in place: %w", err)
	}
	return nil
}

// CleanupStale deletes the "<exe>.old" a previous update left behind.
func CleanupStale(running string) {
	if running == "" {
		return
	}
	_ = os.Remove(running + ".old")
}

// Writable reports whether this build may replace itself: a copy started from a build folder is not the app.
func Writable(running string) bool {
	base := strings.ToLower(filepath.Base(running))
	if !strings.HasPrefix(base, "mptube") || !strings.HasSuffix(base, ".exe") {
		return false
	}
	return filepath.IsAbs(running)
}
