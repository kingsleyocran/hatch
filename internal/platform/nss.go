package platform

import "path/filepath"

// caNSSNickname is the nickname Hatch's CA is stored under in NSS databases
// (Chrome/Chromium and Firefox profiles). It matches the CA's common name.
const caNSSNickname = "Hatch Local Development CA"

// userHomeFromCertPath derives the owning user's home directory from the CA
// certificate path, which lives at <home>/.hatch/ca-cert.pem. Used as a
// fallback when the invoking user cannot be resolved from the environment.
func userHomeFromCertPath(certPath string) string {
	return filepath.Dir(filepath.Dir(certPath))
}

// nssAddArgs builds the certutil arguments to trust the CA (as a CA cert) in the
// NSS database at nssDir.
func nssAddArgs(nssDir, certPath string) []string {
	return []string{"-A", "-d", "sql:" + nssDir, "-t", "C,,", "-n", caNSSNickname, "-i", certPath}
}

// nssDeleteArgs builds the certutil arguments to remove any existing Hatch CA
// from the NSS database at nssDir, so re-installs never duplicate it.
func nssDeleteArgs(nssDir string) []string {
	return []string{"-D", "-d", "sql:" + nssDir, "-n", caNSSNickname}
}
