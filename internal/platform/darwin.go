//go:build darwin

package platform

import (
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const systemKeychain = "/Library/Keychains/System.keychain"

// certCommonName parses the first CERTIFICATE block in pemData and returns its
// Subject CommonName.
func certCommonName(pemData []byte) (string, error) {
	block, _ := pem.Decode(pemData)
	if block == nil || block.Type != "CERTIFICATE" {
		return "", fmt.Errorf("no CERTIFICATE block in PEM data")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return "", fmt.Errorf("parse certificate: %w", err)
	}
	return cert.Subject.CommonName, nil
}

// caKeychains returns the keychains a CA at certPath may have been installed
// into: the System keychain, and the user's login keychain derived from the
// certificate's location (certPath is $HATCH_DIR/ca-cert.pem, and $HATCH_DIR is
// $HOME/.hatch).
func caKeychains(certPath string) []string {
	home := filepath.Dir(filepath.Dir(certPath))
	return []string{
		systemKeychain,
		filepath.Join(home, "Library", "Keychains", "login.keychain-db"),
	}
}

// caTrustFallbackCommand returns the Terminal command a user can run by hand to
// establish trust when the app's own prompt could not (e.g. no GUI session).
func caTrustFallbackCommand(certPath string) string {
	return fmt.Sprintf(
		"sudo security add-trusted-cert -d -r trustRoot -p ssl -k %s %s",
		systemKeychain, certPath,
	)
}

// isCATrusted reports whether the CA at certPath is trusted for the SSL policy.
func isCATrusted(certPath string) bool {
	return exec.Command("security", "verify-cert", "-c", certPath, "-p", "ssl").Run() == nil
}

// purgeCertByName deletes every certificate with the given common name from the
// keychain, looping until none remain (security deletes one match per call).
func purgeCertByName(commonName, keychain string) {
	for i := 0; i < 50; i++ {
		cmd := exec.Command("security", "delete-certificate", "-c", commonName, keychain)
		if err := cmd.Run(); err != nil {
			return
		}
	}
}

type Darwin struct{}

func Current() Platform {
	return &Darwin{}
}

func (d *Darwin) NeedsSudo() bool {
	return true
}

func (d *Darwin) resolverContent(dnsPort int) string {
	return fmt.Sprintf("nameserver 127.0.0.1\nport %d\n", dnsPort)
}

func (d *Darwin) SetupDNS(tld string, dnsPort int) error {
	resolverDir := "/etc/resolver"
	if err := os.MkdirAll(resolverDir, 0755); err != nil {
		return fmt.Errorf("create resolver dir: %w", err)
	}

	path := filepath.Join(resolverDir, tld)
	content := d.resolverContent(dnsPort)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return fmt.Errorf("write resolver file: %w", err)
	}

	return nil
}

func (d *Darwin) TeardownDNS(tld string) error {
	path := filepath.Join("/etc/resolver", tld)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (d *Darwin) pfctlRule(fromPort, toPort int) string {
	return fmt.Sprintf("rdr pass on lo0 inet proto tcp from any to 127.0.0.1 port %d -> 127.0.0.1 port %d\n", fromPort, toPort)
}

func (d *Darwin) SetupPortForward(fromPort, toPort int) error {
	hatchPfConf := "/etc/pf.anchors/com.hatch"
	if err := os.MkdirAll(filepath.Dir(hatchPfConf), 0755); err != nil {
		return err
	}

	rule := d.pfctlRule(fromPort, toPort)

	existing, _ := os.ReadFile(hatchPfConf)
	existingStr := string(existing)
	if !strings.Contains(existingStr, fmt.Sprintf("port %d ->", fromPort)) {
		if err := os.WriteFile(hatchPfConf, []byte(existingStr+rule), 0644); err != nil {
			return fmt.Errorf("write pf rules: %w", err)
		}
	}

	pfConf, _ := os.ReadFile("/etc/pf.conf")
	pfStr := string(pfConf)
	needsUpdate := false

	if !strings.Contains(pfStr, "rdr-anchor \"com.hatch\"") {
		rdrLine := "rdr-anchor \"com.hatch\""
		loadLine := "load anchor \"com.hatch\" from \"/etc/pf.anchors/com.hatch\""

		// rdr-anchor must appear with other rdr-anchors, before filter anchors
		if idx := strings.Index(pfStr, "rdr-anchor \"com.apple"); idx >= 0 {
			endOfLine := strings.Index(pfStr[idx:], "\n")
			if endOfLine >= 0 {
				insertAt := idx + endOfLine + 1
				pfStr = pfStr[:insertAt] + rdrLine + "\n" + pfStr[insertAt:]
			}
		} else {
			pfStr = pfStr + "\n" + rdrLine + "\n"
		}

		// load anchor goes at the end
		if !strings.Contains(pfStr, loadLine) {
			pfStr = pfStr + loadLine + "\n"
		}

		needsUpdate = true
	}

	if needsUpdate {
		if err := os.WriteFile("/etc/pf.conf", []byte(pfStr), 0644); err != nil {
			return fmt.Errorf("update pf.conf: %w", err)
		}
	}

	cmd := exec.Command("pfctl", "-f", "/etc/pf.conf")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("pfctl reload: %s: %w", string(out), err)
	}

	cmd = exec.Command("pfctl", "-e")
	cmd.CombinedOutput()

	return nil
}

func (d *Darwin) TeardownPortForward(fromPort, toPort int) error {
	os.Remove("/etc/pf.anchors/com.hatch")

	pfConf, err := os.ReadFile("/etc/pf.conf")
	if err == nil {
		cleaned := strings.Replace(string(pfConf), "\nrdr-anchor \"com.hatch\"\nload anchor \"com.hatch\" from \"/etc/pf.anchors/com.hatch\"\n", "", 1)
		os.WriteFile("/etc/pf.conf", []byte(cleaned), 0644)
		exec.Command("pfctl", "-f", "/etc/pf.conf").Run()
	}

	return nil
}

func (d *Darwin) launchdPlist(binaryPath, sockPath string) string {
	hatchDir := filepath.Dir(sockPath)
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>com.hatch.daemon</string>
    <key>ProgramArguments</key>
    <array>
        <string>%s</string>
        <string>start</string>
        <string>--foreground</string>
    </array>
    <key>EnvironmentVariables</key>
    <dict>
        <key>HATCH_DIR</key>
        <string>%s</string>
    </dict>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <true/>
    <key>StandardOutPath</key>
    <string>/tmp/hatch.stdout.log</string>
    <key>StandardErrorPath</key>
    <string>/tmp/hatch.stderr.log</string>
</dict>
</plist>`, binaryPath, hatchDir)
}

func (d *Darwin) InstallDaemon(binaryPath, sockPath string) error {
	exec.Command("launchctl", "unload", "/Library/LaunchDaemons/com.hatch.daemon.plist").CombinedOutput()
	exec.Command("launchctl", "unload", filepath.Join(os.Getenv("HOME"), "Library", "LaunchAgents", "com.hatch.daemon.plist")).CombinedOutput()
	os.Remove(filepath.Join(os.Getenv("HOME"), "Library", "LaunchAgents", "com.hatch.daemon.plist"))

	plistPath := "/Library/LaunchDaemons/com.hatch.daemon.plist"
	content := d.launchdPlist(binaryPath, sockPath)

	if err := os.WriteFile(plistPath, []byte(content), 0644); err != nil {
		return fmt.Errorf("write plist: %w", err)
	}

	cmd := exec.Command("launchctl", "load", plistPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl load: %s: %w", string(out), err)
	}

	return nil
}

func (d *Darwin) UninstallDaemon() error {
	plistPath := "/Library/LaunchDaemons/com.hatch.daemon.plist"
	exec.Command("launchctl", "unload", plistPath).CombinedOutput()
	os.Remove(plistPath)
	return nil
}

func (d *Darwin) InstallCA(certPath string) error {
	pemData, err := os.ReadFile(certPath)
	if err != nil {
		return fmt.Errorf("read CA certificate: %w", err)
	}
	cn, err := certCommonName(pemData)
	if err != nil {
		return fmt.Errorf("read CA common name: %w", err)
	}

	// Remove any previously trusted copy, then purge every certificate sharing
	// this CA's common name from both the System and login keychains, so a stale
	// CA can never collide by name with the one we are about to install.
	exec.Command("security", "remove-trusted-cert", "-d", certPath).CombinedOutput()
	for _, keychain := range caKeychains(certPath) {
		purgeCertByName(cn, keychain)
	}

	cmd := exec.Command("security", "add-trusted-cert", "-d", "-r", "trustRoot",
		"-p", "ssl", "-k", systemKeychain, certPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("security add-trusted-cert: %s: %w\n\nTo trust it manually, run:\n  %s",
			string(out), err, caTrustFallbackCommand(certPath))
	}

	// Adding the cert can succeed while the trust-settings change is silently
	// denied (e.g. when run detached from a GUI session). Confirm trust actually
	// took, so we never report false success.
	if !isCATrusted(certPath) {
		return fmt.Errorf("CA added but not trusted; the trust prompt may have been denied or unavailable.\n\nTo trust it manually, run:\n  %s",
			caTrustFallbackCommand(certPath))
	}
	return nil
}

func (d *Darwin) IsCATrusted(certPath string) bool {
	return isCATrusted(certPath)
}

func (d *Darwin) CATrustFallbackCommand(certPath string) string {
	return caTrustFallbackCommand(certPath)
}

// AddHostEntry/RemoveHostEntry are no-ops on macOS: resolution is handled by the
// /etc/resolver wildcard for the TLD.
func (d *Darwin) AddHostEntry(domain string) error    { return nil }
func (d *Darwin) RemoveHostEntry(domain string) error { return nil }
