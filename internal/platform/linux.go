//go:build linux

package platform

import (
	"fmt"
	"os"
	"os/exec"
	osuser "os/user"
	"path/filepath"
)

type Linux struct{}

func Current() Platform {
	return &Linux{}
}

func (l *Linux) NeedsSudo() bool {
	return true
}

func (l *Linux) resolvedConf(dnsPort int) string {
	return fmt.Sprintf("[Resolve]\nDNS=127.0.0.1:%d\nDomains=~test\n", dnsPort)
}

func (l *Linux) SetupDNS(tld string, dnsPort int) error {
	confDir := "/etc/systemd/resolved.conf.d"
	if err := os.MkdirAll(confDir, 0755); err != nil {
		return fmt.Errorf("create resolved config dir: %w", err)
	}

	path := filepath.Join(confDir, "hatch.conf")
	content := l.resolvedConf(dnsPort)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return fmt.Errorf("write resolved config: %w", err)
	}

	cmd := exec.Command("systemctl", "restart", "systemd-resolved")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("restart resolved: %s: %w", string(out), err)
	}

	return nil
}

func (l *Linux) TeardownDNS(tld string) error {
	path := "/etc/systemd/resolved.conf.d/hatch.conf"
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	exec.Command("systemctl", "restart", "systemd-resolved").Run()
	return nil
}

func (l *Linux) iptablesRule(fromPort, toPort int) string {
	return fmt.Sprintf("iptables -t nat -A OUTPUT -p tcp --dport %d -o lo -j REDIRECT --to-port %d", fromPort, toPort)
}

func (l *Linux) SetupPortForward(fromPort, toPort int) error {
	cmd := exec.Command("iptables", "-t", "nat", "-A", "OUTPUT",
		"-p", "tcp", "--dport", fmt.Sprintf("%d", fromPort),
		"-o", "lo", "-j", "REDIRECT", "--to-port", fmt.Sprintf("%d", toPort))
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("iptables: %s: %w", string(out), err)
	}
	return nil
}

func (l *Linux) TeardownPortForward(fromPort, toPort int) error {
	cmd := exec.Command("iptables", "-t", "nat", "-D", "OUTPUT",
		"-p", "tcp", "--dport", fmt.Sprintf("%d", fromPort),
		"-o", "lo", "-j", "REDIRECT", "--to-port", fmt.Sprintf("%d", toPort))
	cmd.Run()
	return nil
}

func (l *Linux) systemdUnit(binaryPath, sockPath string) string {
	hatchDir := filepath.Dir(sockPath)
	return fmt.Sprintf(`[Unit]
Description=Hatch Local Domain Manager
After=network.target

[Service]
Type=simple
Environment=HATCH_DIR=%s
ExecStart=%s start --foreground
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
`, hatchDir, binaryPath)
}

func (l *Linux) InstallDaemon(binaryPath, sockPath string) error {
	exec.Command("systemctl", "stop", "hatch.service").Run()
	exec.Command("systemctl", "--user", "disable", "--now", "hatch.service").Run()
	os.Remove(filepath.Join(os.Getenv("HOME"), ".config", "systemd", "user", "hatch.service"))

	unitPath := "/etc/systemd/system/hatch.service"
	content := l.systemdUnit(binaryPath, sockPath)
	if err := os.WriteFile(unitPath, []byte(content), 0644); err != nil {
		return fmt.Errorf("write unit: %w", err)
	}

	exec.Command("systemctl", "daemon-reload").Run()
	cmd := exec.Command("systemctl", "enable", "--now", "hatch.service")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("enable service: %s: %w", string(out), err)
	}

	if hatchDir := filepath.Dir(sockPath); hatchDir != "" {
		os.Chmod(filepath.Join(hatchDir, "hatch.sock"), 0666)
	}
	return nil
}

func (l *Linux) UninstallDaemon() error {
	exec.Command("systemctl", "disable", "--now", "hatch.service").Run()
	os.Remove("/etc/systemd/system/hatch.service")
	exec.Command("systemctl", "daemon-reload").Run()
	return nil
}

func (l *Linux) InstallCA(certPath string) error {
	data, err := os.ReadFile(certPath)
	if err != nil {
		return err
	}

	installed := false
	// Debian/Ubuntu system trust store.
	if _, err := exec.LookPath("update-ca-certificates"); err == nil {
		dir := "/usr/local/share/ca-certificates"
		if os.MkdirAll(dir, 0755) == nil && os.WriteFile(filepath.Join(dir, "hatch-ca.crt"), data, 0644) == nil {
			if out, err := exec.Command("update-ca-certificates").CombinedOutput(); err == nil {
				installed = true
			} else {
				fmt.Fprintf(os.Stderr, "warning: update-ca-certificates: %s\n", string(out))
			}
		}
	}
	// Fedora/RHEL/Arch system trust store.
	if _, err := exec.LookPath("update-ca-trust"); err == nil {
		dir := "/etc/pki/ca-trust/source/anchors"
		if os.MkdirAll(dir, 0755) == nil && os.WriteFile(filepath.Join(dir, "hatch-ca.crt"), data, 0644) == nil {
			if err := exec.Command("update-ca-trust").Run(); err == nil {
				installed = true
			}
		}
	}

	// Browsers use their own NSS cert DBs, not the system store. Install there
	// too, best-effort, running certutil as the invoking (unprivileged) user so
	// the per-user DB files keep their ownership.
	installCAIntoNSS(certPath)

	if !installed {
		return fmt.Errorf("no supported system trust store found (need update-ca-certificates or update-ca-trust)")
	}
	return nil
}

// installCAIntoNSS adds the CA to the current user's Chrome/Chromium and
// Firefox NSS databases, if they exist. Best-effort: missing certutil or no
// browser DB is silently skipped.
func installCAIntoNSS(certPath string) {
	user, home := unprivilegedUser(certPath)
	if user == "" || home == "" {
		return
	}

	var dirs []string
	if d := filepath.Join(home, ".pki", "nssdb"); hasFile(filepath.Join(d, "cert9.db")) {
		dirs = append(dirs, d)
	}
	for _, base := range []string{
		filepath.Join(home, ".mozilla", "firefox"),
		filepath.Join(home, "snap", "firefox", "common", ".mozilla", "firefox"),
	} {
		entries, _ := os.ReadDir(base)
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			d := filepath.Join(base, e.Name())
			if hasFile(filepath.Join(d, "cert9.db")) {
				dirs = append(dirs, d)
			}
		}
	}

	for _, d := range dirs {
		runAsUser(user, "certutil", nssDeleteArgs(d)...)
		runAsUser(user, "certutil", nssAddArgs(d, certPath)...)
	}
}

func unprivilegedUser(certPath string) (name, home string) {
	if u := os.Getenv("SUDO_USER"); u != "" {
		if uu, err := osuser.Lookup(u); err == nil {
			return uu.Username, uu.HomeDir
		}
		return u, userHomeFromCertPath(certPath)
	}
	if uid := os.Getenv("PKEXEC_UID"); uid != "" {
		if uu, err := osuser.LookupId(uid); err == nil {
			return uu.Username, uu.HomeDir
		}
	}
	return "", ""
}

func runAsUser(user, name string, args ...string) {
	full := append([]string{"-u", user, name}, args...)
	exec.Command("sudo", full...).Run()
}

func hasFile(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (l *Linux) IsCATrusted(certPath string) bool { return true }

func (l *Linux) CATrustFallbackCommand(certPath string) string {
	return fmt.Sprintf(`certutil -d sql:$HOME/.pki/nssdb -A -t "C,," -n %q -i %s`, caNSSNickname, certPath)
}

// AddHostEntry/RemoveHostEntry are no-ops on Linux: resolution is handled by the
// systemd-resolved drop-in for the TLD.
func (l *Linux) AddHostEntry(domain string) error    { return nil }
func (l *Linux) RemoveHostEntry(domain string) error { return nil }
