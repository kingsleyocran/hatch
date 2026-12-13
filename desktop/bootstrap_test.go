package main

import "testing"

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
