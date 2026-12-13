//go:build windows

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

type Windows struct{}

func Current() Platform {
	return &Windows{}
}

func (w *Windows) NeedsSudo() bool {
	return true
}

func (w *Windows) hostsEntry(domain string) string {
	return fmt.Sprintf("127.0.0.1\t%s\n", domain)
}

func (w *Windows) SetupDNS(tld string, dnsPort int) error {
	// Windows lacks per-TLD resolver; fall back to hosts file.
	// Individual domains are added in the daemon's Add handler.
	return nil
}

func (w *Windows) TeardownDNS(tld string) error {
	return nil
}

func (w *Windows) netshArgs(fromPort, toPort int) []string {
	return []string{
		"interface", "portproxy", "add", "v4tov4",
		fmt.Sprintf("listenport=%d", fromPort),
		"listenaddress=127.0.0.1",
		fmt.Sprintf("connectport=%d", toPort),
		"connectaddress=127.0.0.1",
	}
}

func (w *Windows) SetupPortForward(fromPort, toPort int) error {
	args := w.netshArgs(fromPort, toPort)
	cmd := exec.Command("netsh", args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("netsh: %s: %w", string(out), err)
	}
	return nil
}

func (w *Windows) TeardownPortForward(fromPort, toPort int) error {
	cmd := exec.Command("netsh", "interface", "portproxy", "delete", "v4tov4",
		fmt.Sprintf("listenport=%d", fromPort), "listenaddress=127.0.0.1")
	cmd.Run()
	return nil
}

func (w *Windows) InstallDaemon(binaryPath, sockPath string) error {
	cmd := exec.Command("schtasks", "/create",
		"/tn", "HatchDaemon",
		"/tr", fmt.Sprintf(`"%s" start --foreground`, binaryPath),
		"/sc", "onlogon",
		"/rl", "highest",
		"/f")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("schtasks: %s: %w", string(out), err)
	}
	return nil
}

func (w *Windows) UninstallDaemon() error {
	cmd := exec.Command("schtasks", "/delete", "/tn", "HatchDaemon", "/f")
	cmd.Run()
	return nil
}

func (w *Windows) InstallCA(certPath string) error {
	cmd := exec.Command("certutil", "-addstore", "Root", certPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("certutil: %s: %w", string(out), err)
	}
	return nil
}

func (w *Windows) IsCATrusted(certPath string) bool { return true }

func (w *Windows) CATrustFallbackCommand(certPath string) string { return "" }

func (w *Windows) AddHostEntry(domain string) error {
	return updateHostsFile(func(c string) string { return hostsWithEntry(c, domain) })
}

func (w *Windows) RemoveHostEntry(domain string) error {
	return updateHostsFile(func(c string) string { return hostsWithoutEntry(c, domain) })
}

func updateHostsFile(transform func(string) string) error {
	path := hostsFilePath()
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read hosts file: %w", err)
	}
	out := transform(string(data))
	if out == string(data) {
		return nil
	}
	if err := os.WriteFile(path, []byte(out), 0644); err != nil {
		return fmt.Errorf("write hosts file: %w", err)
	}
	return nil
}

func hostsFilePath() string {
	return filepath.Join(os.Getenv("SYSTEMROOT"), "System32", "drivers", "etc", "hosts")
}
