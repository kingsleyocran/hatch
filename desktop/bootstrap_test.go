package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupCommand(t *testing.T) {
	const bin = "/home/u/.hatch/bin/hatch"
	const dir = "/home/u/.hatch"

	t.Run("darwin", func(t *testing.T) {
		name, args := setupCommand("darwin", bin, dir)
		if name != "osascript" {
			t.Fatalf("name = %q, want osascript", name)
		}
		joined := strings.Join(args, " ")
		for _, want := range []string{
			"with administrator privileges",
			"Hatch needs to configure local DNS",
			"HATCH_DIR=" + dir,
			bin + " setup",
		} {
			if !strings.Contains(joined, want) {
				t.Errorf("darwin args missing %q; got %q", want, joined)
			}
		}
	})

	t.Run("linux", func(t *testing.T) {
		name, args := setupCommand("linux", bin, dir)
		if name != "pkexec" {
			t.Fatalf("name = %q, want pkexec", name)
		}
		joined := strings.Join(args, " ")
		for _, want := range []string{"env", "HATCH_DIR=" + dir, bin, "setup"} {
			if !strings.Contains(joined, want) {
				t.Errorf("linux args missing %q; got %q", want, joined)
			}
		}
	})

	t.Run("windows", func(t *testing.T) {
		name, args := setupCommand("windows", bin, dir)
		if name != "powershell" {
			t.Fatalf("name = %q, want powershell", name)
		}
		joined := strings.Join(args, " ")
		for _, want := range []string{"Start-Process", "RunAs", "-Wait", "setup"} {
			if !strings.Contains(joined, want) {
				t.Errorf("windows args missing %q; got %q", want, joined)
			}
		}
	})
}

func TestTrustCommand(t *testing.T) {
	const bin = "/home/u/.hatch/bin/hatch"
	name, args := trustCommand(bin)
	if name != bin {
		t.Errorf("name = %q, want %q (runs as the user, not pre-elevated)", name, bin)
	}
	if len(args) != 1 || args[0] != "trust-ca" {
		t.Errorf("args = %v, want [trust-ca]", args)
	}
}

func TestPlatformAssetName(t *testing.T) {
	cases := []struct {
		goos, goarch string
		want         string
		wantErr      bool
	}{
		{"darwin", "arm64", "hatch-darwin-arm64", false},
		{"darwin", "amd64", "hatch-darwin-amd64", false},
		{"linux", "amd64", "hatch-linux-amd64", false},
		{"linux", "arm64", "hatch-linux-arm64", false},
		{"windows", "amd64", "hatch-windows-amd64.exe", false},
		{"plan9", "amd64", "", true},
		{"darwin", "mips", "", true},
	}
	for _, c := range cases {
		got, err := platformAssetName(c.goos, c.goarch)
		if c.wantErr {
			if err == nil {
				t.Errorf("platformAssetName(%q,%q) err = nil, want error", c.goos, c.goarch)
			}
			continue
		}
		if err != nil {
			t.Errorf("platformAssetName(%q,%q) unexpected err: %v", c.goos, c.goarch, err)
		}
		if got != c.want {
			t.Errorf("platformAssetName(%q,%q) = %q, want %q", c.goos, c.goarch, got, c.want)
		}
	}
}

func TestPickAssetURL(t *testing.T) {
	assets := []releaseAsset{
		{Name: "hatch-linux-amd64", URL: "https://example/linux"},
		{Name: "hatch-darwin-arm64", URL: "https://example/darwin"},
	}
	if url, ok := pickAssetURL(assets, "hatch-darwin-arm64"); !ok || url != "https://example/darwin" {
		t.Errorf("pickAssetURL match = (%q,%v), want (%q,true)", url, ok, "https://example/darwin")
	}
	if url, ok := pickAssetURL(assets, "hatch-windows-amd64.exe"); ok || url != "" {
		t.Errorf("pickAssetURL no-match = (%q,%v), want (\"\",false)", url, ok)
	}
}

func TestSetupDonePath(t *testing.T) {
	cases := []struct {
		goos, tld, hatchDir, want string
	}{
		{"darwin", "test", "/home/u/.hatch", "/etc/resolver/test"},
		{"darwin", "local", "/home/u/.hatch", "/etc/resolver/local"},
		{"linux", "test", "/home/u/.hatch", "/etc/systemd/resolved.conf.d/hatch.conf"},
		{"windows", "test", "/home/u/.hatch", filepath.Join("/home/u/.hatch", ".setup-done")},
	}
	for _, c := range cases {
		if got := setupDonePath(c.goos, c.tld, c.hatchDir); got != c.want {
			t.Errorf("setupDonePath(%q,%q,%q) = %q, want %q", c.goos, c.tld, c.hatchDir, got, c.want)
		}
	}
}

func TestDownloadToWritesExecutable(t *testing.T) {
	body := []byte("#!/bin/sh\necho hatch\n")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(body)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "hatch")
	if err := downloadTo(srv.URL, dest); err != nil {
		t.Fatalf("downloadTo error: %v", err)
	}

	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read dest: %v", err)
	}
	if string(got) != string(body) {
		t.Errorf("content = %q, want %q", got, body)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode()&0o111 == 0 {
		t.Errorf("mode = %v, want executable bit set", info.Mode())
	}
}

func TestDownloadToFollowsRedirect(t *testing.T) {
	body := []byte("binary-bytes")
	final := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(body)
	}))
	defer final.Close()
	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, final.URL, http.StatusFound)
	}))
	defer redir.Close()

	dest := filepath.Join(t.TempDir(), "hatch")
	if err := downloadTo(redir.URL, dest); err != nil {
		t.Fatalf("downloadTo error: %v", err)
	}
	got, _ := os.ReadFile(dest)
	if string(got) != string(body) {
		t.Errorf("content = %q, want %q (redirect not followed)", got, body)
	}
}

func TestDownloadToLeavesNoFileOnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "hatch")
	if err := downloadTo(srv.URL, dest); err == nil {
		t.Fatal("downloadTo error = nil, want error on 500")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Errorf("dest exists after failed download, want absent")
	}
}
