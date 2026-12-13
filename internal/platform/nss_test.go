package platform

import (
	"reflect"
	"testing"
)

func TestUserHomeFromCertPath(t *testing.T) {
	if got := userHomeFromCertPath("/home/bob/.hatch/ca-cert.pem"); got != "/home/bob" {
		t.Errorf("userHomeFromCertPath = %q, want /home/bob", got)
	}
}

func TestNSSAddArgs(t *testing.T) {
	got := nssAddArgs("/home/bob/.pki/nssdb", "/home/bob/.hatch/ca-cert.pem")
	want := []string{"-A", "-d", "sql:/home/bob/.pki/nssdb", "-t", "C,,", "-n", caNSSNickname, "-i", "/home/bob/.hatch/ca-cert.pem"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("nssAddArgs = %v, want %v", got, want)
	}
}

func TestNSSDeleteArgs(t *testing.T) {
	got := nssDeleteArgs("/home/bob/.pki/nssdb")
	want := []string{"-D", "-d", "sql:/home/bob/.pki/nssdb", "-n", caNSSNickname}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("nssDeleteArgs = %v, want %v", got, want)
	}
}
