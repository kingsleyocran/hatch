//go:build darwin

package platform

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"reflect"
	"strings"
	"testing"
	"time"
)

func makeTestCertPEM(t *testing.T, cn string) []byte {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: cn},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func TestCertCommonName(t *testing.T) {
	cn, err := certCommonName(makeTestCertPEM(t, "Hatch Local Development CA"))
	if err != nil {
		t.Fatalf("certCommonName: %v", err)
	}
	if cn != "Hatch Local Development CA" {
		t.Errorf("cn = %q, want %q", cn, "Hatch Local Development CA")
	}
}

func TestCertCommonNameInvalid(t *testing.T) {
	if _, err := certCommonName([]byte("not a pem")); err == nil {
		t.Error("expected error for invalid PEM")
	}
}

func TestCATrustFallbackCommand(t *testing.T) {
	got := caTrustFallbackCommand("/Users/bob/.hatch/ca-cert.pem")
	want := "sudo security add-trusted-cert -d -r trustRoot -p ssl -k /Library/Keychains/System.keychain /Users/bob/.hatch/ca-cert.pem"
	if got != want {
		t.Errorf("caTrustFallbackCommand =\n  %q\nwant\n  %q", got, want)
	}
}

func TestCAKeychains(t *testing.T) {
	got := caKeychains("/Users/bob/.hatch/ca-cert.pem")
	want := []string{
		"/Library/Keychains/System.keychain",
		"/Users/bob/Library/Keychains/login.keychain-db",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("caKeychains = %v, want %v", got, want)
	}
}

func TestDarwinResolverFileContent(t *testing.T) {
	d := &Darwin{}
	content := d.resolverContent(15353)

	if !strings.Contains(content, "nameserver 127.0.0.1") {
		t.Error("resolver content should contain nameserver 127.0.0.1")
	}
	if !strings.Contains(content, "port 15353") {
		t.Error("resolver content should contain port 15353")
	}
}

func TestDarwinLaunchdPlistContent(t *testing.T) {
	d := &Darwin{}
	content := d.launchdPlist("/usr/local/bin/hatch", "/tmp/hatch.sock")

	if !strings.Contains(content, "/usr/local/bin/hatch") {
		t.Error("plist should contain binary path")
	}
	if !strings.Contains(content, "com.hatch.daemon") {
		t.Error("plist should contain service label")
	}
}

func TestDarwinPfctlRuleContent(t *testing.T) {
	d := &Darwin{}
	content := d.pfctlRule(80, 8443)

	if !strings.Contains(content, "rdr pass on lo0") {
		t.Error("pfctl rule should redirect on lo0")
	}
	if !strings.Contains(content, "port 80") {
		t.Error("pfctl rule should contain from port")
	}
	if !strings.Contains(content, "port 8443") {
		t.Error("pfctl rule should contain to port")
	}
}

func TestDarwinNeedsSudo(t *testing.T) {
	d := &Darwin{}
	if !d.NeedsSudo() {
		t.Error("Darwin should need sudo for setup")
	}
}
