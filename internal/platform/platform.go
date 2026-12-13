package platform

type Platform interface {
	SetupDNS(tld string, dnsPort int) error
	TeardownDNS(tld string) error
	SetupPortForward(fromPort, toPort int) error
	TeardownPortForward(fromPort, toPort int) error
	InstallDaemon(binaryPath, sockPath string) error
	UninstallDaemon() error
	InstallCA(certPath string) error
	IsCATrusted(certPath string) bool
	CATrustFallbackCommand(certPath string) string
	// AddHostEntry/RemoveHostEntry manage name resolution for a domain where the
	// platform has no per-TLD DNS resolver (Windows uses the hosts file). On
	// platforms that resolve via a DNS resolver (macOS, Linux) these are no-ops.
	AddHostEntry(domain string) error
	RemoveHostEntry(domain string) error
	NeedsSudo() bool
}
