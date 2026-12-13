package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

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

// EnvStatus reports what first-run setup still needs to do.
type EnvStatus struct {
	CLIInstalled  bool `json:"cliInstalled"`
	SetupDone     bool `json:"setupDone"`
	DaemonRunning bool `json:"daemonRunning"`
}

// setupDonePath returns the file whose existence signals that `hatch setup`
// has already run for this platform and TLD.
func setupDonePath(goos, tld, hatchDir string) string {
	switch goos {
	case "darwin":
		return "/etc/resolver/" + tld
	case "linux":
		return "/etc/systemd/resolved.conf.d/hatch.conf"
	default:
		return filepath.Join(hatchDir, ".setup-done")
	}
}

// CheckEnvironment reports whether the CLI is installed, setup has run, and the
// daemon is up — so the frontend can decide whether to show the first-run flow.
func (a *App) CheckEnvironment() EnvStatus {
	cli := false
	if _, err := os.Stat(cliPath()); err == nil {
		cli = true
	} else if _, err := exec.LookPath("hatch"); err == nil {
		cli = true
	}

	tld := "test"
	if cfg, err := config.Load(config.DefaultPath()); err == nil && cfg.DefaultTLD != "" {
		tld = cfg.DefaultTLD
	}
	_, err := os.Stat(setupDonePath(runtime.GOOS, tld, config.Dir()))
	setup := err == nil

	return EnvStatus{
		CLIInstalled:  cli,
		SetupDone:     setup,
		DaemonRunning: a.IsDaemonRunning(),
	}
}

// setupCommand builds the per-OS privileged invocation of `hatch setup`,
// triggering a single admin prompt. HATCH_DIR is passed so setup can chown the
// config back to the user.
func setupCommand(goos, binary, hatchDir string) (string, []string) {
	switch goos {
	case "darwin":
		script := fmt.Sprintf(
			`do shell script "HATCH_DIR=%s %s setup" with prompt "Hatch needs to configure local DNS, install its background service, and set up a trusted certificate authority for HTTPS." with administrator privileges`,
			hatchDir, binary,
		)
		return "osascript", []string{"-e", script}
	case "linux":
		return "pkexec", []string{"env", "HATCH_DIR=" + hatchDir, binary, "setup"}
	default: // windows
		return "powershell", []string{"-Command",
			fmt.Sprintf(`Start-Process '%s' -ArgumentList 'setup' -Verb RunAs -Wait`, binary)}
	}
}

// RunSetup runs `hatch setup` behind one admin prompt. A cancelled or failed
// prompt is returned as an error so the frontend can offer a retry.
func (a *App) RunSetup() error {
	name, args := setupCommand(runtime.GOOS, cliPath(), config.Dir())
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("setup failed: %s", msg)
	}
	return nil
}
