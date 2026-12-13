package daemon

import (
	"path/filepath"
	"testing"

	"github.com/kingsleyocran/hatch/internal/config"
	"github.com/kingsleyocran/hatch/internal/project"
)

func TestDaemonRunning(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.DNSPort = 0
	cfg.DaemonPort = 0

	sockPath := filepath.Join(dir, "hatch.sock")
	store, err := project.Load(filepath.Join(dir, "projects.yaml"))
	if err != nil {
		t.Fatalf("load store: %v", err)
	}

	d := NewDaemon(cfg, store, sockPath)

	if d.Running() {
		t.Error("Running() = true before Start, want false")
	}

	if err := d.Start(); err != nil {
		t.Fatalf("Start() error: %v", err)
	}

	if !d.Running() {
		t.Error("Running() = false after Start, want true")
	}

	if err := d.Stop(); err != nil {
		t.Fatalf("Stop() error: %v", err)
	}

	if d.Running() {
		t.Error("Running() = true after Stop, want false")
	}
}

func TestDaemonDoubleStart(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.DNSPort = 0
	cfg.DaemonPort = 0

	sockPath := filepath.Join(dir, "hatch.sock")
	store, err := project.Load(filepath.Join(dir, "projects.yaml"))
	if err != nil {
		t.Fatalf("load store: %v", err)
	}

	d := NewDaemon(cfg, store, sockPath)

	if err := d.Start(); err != nil {
		t.Fatalf("Start() error: %v", err)
	}
	defer d.Stop()

	err = d.Start()
	if err == nil {
		t.Error("second Start() should return error")
	}
}

func TestDaemonAddWiresWatchAndResolver(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.DNSPort = 0
	cfg.DaemonPort = 0

	store, err := project.Load(filepath.Join(dir, "projects.yaml"))
	if err != nil {
		t.Fatalf("load store: %v", err)
	}

	d := NewDaemon(cfg, store, filepath.Join(dir, "hatch.sock"))

	resp := d.handleRequest(Request{Action: ActionAdd, Domain: "a.test", Port: 54321, Dir: "/p/a"})
	if !resp.OK {
		t.Fatalf("add failed: %s", resp.Message)
	}

	found := false
	for _, p := range d.watcher.WatchedPorts() {
		if p == 54321 {
			found = true
		}
	}
	if !found {
		t.Errorf("port 54321 not watched after add: %v", d.watcher.WatchedPorts())
	}

	if dir, ok := d.watcher.WatchedDir(54321); !ok || dir != "/p/a" {
		t.Errorf("WatchedDir(54321) = (%q, %v), want (%q, true) — project dir not threaded into watcher", dir, ok, "/p/a")
	}

	if d.dirResolver == nil {
		t.Fatal("daemon dirResolver is nil — liveness cannot be directory-aware")
	}
	if d.dirResolver() == nil {
		t.Error("dirResolver() returned nil map")
	}
}

func TestDaemonHandleUnknownAction(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.DNSPort = 0
	cfg.DaemonPort = 0

	store, err := project.Load(filepath.Join(dir, "projects.yaml"))
	if err != nil {
		t.Fatalf("load store: %v", err)
	}

	d := NewDaemon(cfg, store, filepath.Join(dir, "hatch.sock"))

	resp := d.handleRequest(Request{Action: "bogus"})
	if resp.OK {
		t.Error("handleRequest with unknown action should return OK=false")
	}
}
