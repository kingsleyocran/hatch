package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	"github.com/kingsleyocran/hatch/internal/config"
)

const (
	userAgent  = "hatch-desktop"
	releaseAPI = "https://api.github.com/repos/kingsleyocran/hatch/releases/latest"
)

// releaseAsset is one downloadable file attached to a GitHub release.
type releaseAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

// platformAssetName returns the release asset filename for the given GOOS/GOARCH,
// matching the names produced by .github/workflows/release.yml.
func platformAssetName(goos, goarch string) (string, error) {
	var osName string
	switch goos {
	case "darwin", "linux", "windows":
		osName = goos
	default:
		return "", fmt.Errorf("unsupported OS: %s", goos)
	}

	var archName string
	switch goarch {
	case "amd64", "arm64":
		archName = goarch
	default:
		return "", fmt.Errorf("unsupported architecture: %s", goarch)
	}

	name := fmt.Sprintf("hatch-%s-%s", osName, archName)
	if goos == "windows" {
		name += ".exe"
	}
	return name, nil
}

// pickAssetURL returns the download URL of the asset with the given name.
func pickAssetURL(assets []releaseAsset, name string) (string, bool) {
	for _, a := range assets {
		if a.Name == name {
			return a.URL, true
		}
	}
	return "", false
}

// cliPath is where the Hatch CLI is installed, matching the VS Code extension.
func cliPath() string {
	return filepath.Join(config.Dir(), "bin", "hatch")
}

// downloadTo fetches url and writes it to dest as an executable. It downloads to
// a temp file and atomically renames on success, so a failed download never
// leaves a partial binary in place. Redirects are followed.
func downloadTo(url, dest string) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("download %s: HTTP %d", url, resp.StatusCode)
	}

	tmp := dest + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// InstallCLI downloads the Hatch CLI for this platform from the latest GitHub
// release into cliPath().
func (a *App) InstallCLI() error {
	name, err := platformAssetName(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodGet, releaseAPI, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("fetch latest release: HTTP %d", resp.StatusCode)
	}

	var release struct {
		Assets []releaseAsset `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return fmt.Errorf("parse release: %w", err)
	}

	url, ok := pickAssetURL(release.Assets, name)
	if !ok {
		return fmt.Errorf("no release asset named %q for this platform", name)
	}

	if err := os.MkdirAll(filepath.Dir(cliPath()), 0o755); err != nil {
		return err
	}
	return downloadTo(url, cliPath())
}
