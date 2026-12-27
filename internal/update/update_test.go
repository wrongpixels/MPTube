package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		current, latest string
		want            bool
	}{
		{"1.0.0", "v1.1.0", true},
		{"1.0.0", "v1.0.1", true},
		{"1.0.0", "v2.0.0", true},
		{"1.1.0", "v1.1.0", false},
		{"1.2.0", "v1.1.9", false},
		// A tag nobody can read is never an update: replacing the app on a guess is worse than waiting.
		{"1.0.0", "nightly", false},
		{"", "v1.1.0", false},
		{"1.0", "v1.1.0", false},
	}
	for _, c := range cases {
		if got := Newer(c.current, c.latest); got != c.want {
			t.Fatalf("Newer(%q, %q) = %v", c.current, c.latest, got)
		}
	}
}

func TestPickNeedsTheExeAndItsChecksums(t *testing.T) {
	release := Release{Tag: "v1.1.0", Assets: []Asset{
		{Name: "MPTube-v1.1.0.exe", URL: "https://example.invalid/exe", Size: 5 << 20},
		{Name: SumsName, URL: "https://example.invalid/sums", Size: 120},
	}}
	exe, sums, ok := Pick(release, "1.1.0")
	if !ok || exe.Name != "MPTube-v1.1.0.exe" || sums.Name != SumsName {
		t.Fatalf("pick %v %v %v", exe, sums, ok)
	}
	// Another version's exe, or no checksums, is not an update this app can install.
	if _, _, ok := Pick(release, "1.2.0"); ok {
		t.Fatal("picked another version")
	}
	if _, _, ok := Pick(Release{Tag: "v1.1.0", Assets: release.Assets[:1]}, "1.1.0"); ok {
		t.Fatal("picked a release with no checksums")
	}
	plain := Release{Tag: "v1.1.0", Assets: []Asset{
		{Name: "MPTube-v1.1.0.exe", URL: "http://example.invalid/exe", Size: 5 << 20},
		{Name: SumsName, URL: "https://example.invalid/sums", Size: 120},
	}}
	if _, _, ok := Pick(plain, "1.1.0"); ok {
		t.Fatal("picked a plain-http exe")
	}
}

func TestParseSumsAndVerify(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "MPTube-v1.1.0.exe")
	body := []byte("an exe")
	if err := os.WriteFile(file, body, 0o644); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(body)
	sums := ParseSums("not a line\n" + hex.EncodeToString(digest[:]) + "  MPTube-v1.1.0.exe\n")
	if err := Verify(file, "MPTube-v1.1.0.exe", sums); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := Verify(file, "MPTube-v1.2.0.exe", sums); err == nil {
		t.Fatal("a file with no line in the sums passed")
	}
	if err := Verify(file, "MPTube-v1.1.0.exe", ParseSums("00")); err == nil {
		t.Fatal("a wrong checksum passed")
	}
}

func TestSwapAndCleanup(t *testing.T) {
	dir := t.TempDir()
	running := filepath.Join(dir, "MPTube.exe")
	downloaded := filepath.Join(dir, "MPTube-v1.1.0.exe")
	if err := os.WriteFile(running, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(downloaded, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Swap(running, downloaded); err != nil {
		t.Fatalf("swap: %v", err)
	}
	got, err := os.ReadFile(running)
	if err != nil || string(got) != "new" {
		t.Fatalf("running is %q %v", got, err)
	}
	if _, err := os.Stat(running + ".old"); err != nil {
		t.Fatalf("the old exe was not kept for cleanup: %v", err)
	}
	CleanupStale(running)
	if _, err := os.Stat(running + ".old"); !os.IsNotExist(err) {
		t.Fatalf("cleanup kept the old exe: %v", err)
	}
	// A swap that cannot place the new exe leaves the running one where it was.
	if err := Swap(running, filepath.Join(dir, "missing.exe")); err == nil {
		t.Fatal("a missing download swapped")
	}
	if got, err := os.ReadFile(running); err != nil || string(got) != "new" {
		t.Fatalf("after the failed swap the exe is %q %v", got, err)
	}
}

func TestWritable(t *testing.T) {
	if !Writable(`C:\Apps\MPTube.exe`) {
		t.Fatal("an installed exe was called unwritable")
	}
	if Writable(`C:\Users\me\AppData\Local\Temp\go-build\youtubemp3.exe`) {
		t.Fatal("a go run copy was called writable")
	}
}

func TestLatestReadsTheApiShape(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/wrongpixels/MPTube/releases/latest" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"tag_name":"v1.1.0","body":"notes","assets":[{"name":"MPTube-v1.1.0.exe","browser_download_url":"https://example.invalid/exe","size":1024}]}`))
	}))
	defer server.Close()
	release, err := Latest(context.Background(), server.Client(), server.URL, "wrongpixels/MPTube")
	if err != nil {
		t.Fatalf("latest: %v", err)
	}
	if release.Tag != "v1.1.0" || len(release.Assets) != 1 || release.Assets[0].Size != 1024 {
		t.Fatalf("release %+v", release)
	}
}

// The whole way: ask, pick, download, check, swap — against a release this test serves.
func TestTheWholeUpdateFlow(t *testing.T) {
	payload := []byte("the new exe")
	digest := sha256.Sum256(payload)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/wrongpixels/MPTube/releases/latest":
			_, _ = w.Write([]byte(`{"tag_name":"v1.1.0","assets":[
				{"name":"MPTube-v1.1.0.exe","browser_download_url":"` + "https://" + r.Host + `/asset/exe","size":11},
				{"name":"SHA256SUMS.txt","browser_download_url":"https://` + r.Host + `/asset/sums","size":120}]}`))
		case "/asset/exe":
			_, _ = w.Write(payload)
		case "/asset/sums":
			_, _ = w.Write([]byte(hex.EncodeToString(digest[:]) + "  MPTube-v1.1.0.exe\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ctx := context.Background()
	release, err := Latest(ctx, server.Client(), server.URL, "wrongpixels/MPTube")
	if err != nil {
		t.Fatal(err)
	}
	if !Newer("1.0.0", release.Tag) {
		t.Fatalf("1.0.0 was not told about %s", release.Tag)
	}
	exe, sums, ok := Pick(release, "1.1.0")
	if !ok {
		t.Fatal("no installable asset")
	}
	sumsBody, err := getText(ctx, server.Client(), sums.URL)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	running := filepath.Join(dir, "MPTube.exe")
	if err := os.WriteFile(running, []byte("the old exe"), 0o644); err != nil {
		t.Fatal(err)
	}
	downloaded := filepath.Join(dir, exe.Name)
	if err := Fetch(ctx, server.Client(), exe.URL, downloaded, exe.Size, nil); err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if err := Verify(downloaded, exe.Name, ParseSums(sumsBody)); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := Swap(running, downloaded); err != nil {
		t.Fatalf("swap: %v", err)
	}
	got, err := os.ReadFile(running)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("after the update the exe is %q %v", got, err)
	}
	CleanupStale(running)
	if _, err := os.Stat(running + ".old"); !os.IsNotExist(err) {
		t.Fatalf("the old exe is still there: %v", err)
	}
}

func getText(ctx context.Context, client *http.Client, rawURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return string(body), err
}
