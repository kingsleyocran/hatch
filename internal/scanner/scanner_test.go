package scanner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectProjectNode(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name": "cayacart-web"}`), 0644)

	name, ptype := DetectProject(dir)
	if name != "cayacart-web" {
		t.Errorf("name = %q, want %q", name, "cayacart-web")
	}
	if ptype != "node" {
		t.Errorf("type = %q, want %q", ptype, "node")
	}
}

func TestDetectProjectGo(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module github.com/example/myapp\n\ngo 1.26\n"), 0644)

	name, ptype := DetectProject(dir)
	if name != "myapp" {
		t.Errorf("name = %q, want %q", name, "myapp")
	}
	if ptype != "go" {
		t.Errorf("type = %q, want %q", ptype, "go")
	}
}

func TestDetectProjectCargo(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "Cargo.toml"), []byte("[package]\nname = \"rustapp\"\n"), 0644)

	name, ptype := DetectProject(dir)
	if name != "rustapp" {
		t.Errorf("name = %q, want %q", name, "rustapp")
	}
	if ptype != "rust" {
		t.Errorf("type = %q, want %q", ptype, "rust")
	}
}

func TestDetectProjectPython(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "pyproject.toml"), []byte("[project]\nname = \"pyapp\"\n"), 0644)

	name, ptype := DetectProject(dir)
	if name != "pyapp" {
		t.Errorf("name = %q, want %q", name, "pyapp")
	}
	if ptype != "python" {
		t.Errorf("type = %q, want %q", ptype, "python")
	}
}

func TestDirMatches(t *testing.T) {
	cases := []struct {
		name     string
		actual   string
		expected string
		want     bool
	}{
		{"exact", "/home/a/proj", "/home/a/proj", true},
		{"nested", "/home/a/proj/apps/web", "/home/a/proj", true},
		{"trailing slash", "/home/a/proj/", "/home/a/proj", true},
		{"prefix not nested", "/home/a/projX", "/home/a/proj", false},
		{"sibling", "/home/a/other", "/home/a/proj", false},
		{"empty actual", "", "/home/a/proj", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := DirMatches(c.actual, c.expected); got != c.want {
				t.Errorf("DirMatches(%q, %q) = %v, want %v", c.actual, c.expected, got, c.want)
			}
		})
	}
}

func TestDirMatchesSymlink(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}

	if !DirMatches(real, link) {
		t.Errorf("DirMatches(real, symlink-to-real) = false, want true")
	}
	if !DirMatches(filepath.Join(real, "sub"), link) {
		t.Errorf("DirMatches(real/sub, symlink-to-real) = false, want true")
	}
}

func TestDetectProjectFallback(t *testing.T) {
	dir := t.TempDir()

	name, ptype := DetectProject(dir)
	expected := filepath.Base(dir)
	if name != expected {
		t.Errorf("name = %q, want folder name %q", name, expected)
	}
	if ptype != "" {
		t.Errorf("type = %q, want empty", ptype)
	}
}
