package main

import "fmt"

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
