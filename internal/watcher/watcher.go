package watcher

import (
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/kingsleyocran/hatch/internal/scanner"
)

type portState struct {
	alive    bool
	reported bool
	dir      string
}

type Watcher struct {
	mu          sync.RWMutex
	ports       map[int]*portState
	interval    time.Duration
	onChange    func(port int, alive bool)
	dirResolver func() map[int]string
	quit        chan struct{}
	wg          sync.WaitGroup
}

// New creates a Watcher. dirResolver, when non-nil, returns the current
// map of listening port -> process working directory; it makes liveness
// directory-aware. A nil resolver (or a port the resolver does not know)
// falls back to listening-only liveness.
func New(interval time.Duration, onChange func(port int, alive bool), dirResolver func() map[int]string) *Watcher {
	return &Watcher{
		ports:       make(map[int]*portState),
		interval:    interval,
		onChange:    onChange,
		dirResolver: dirResolver,
		quit:        make(chan struct{}),
	}
}

// Watch registers a port with the project directory expected to own it.
// An empty dir means "no expectation" (listening-only liveness).
func (w *Watcher) Watch(port int, dir string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ports[port] = &portState{dir: dir}
}

func (w *Watcher) Unwatch(port int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.ports, port)
}

func (w *Watcher) WatchedPorts() []int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	var ports []int
	for p := range w.ports {
		ports = append(ports, p)
	}
	return ports
}

// WatchedDir returns the project directory registered for a watched port,
// and whether the port is watched.
func (w *Watcher) WatchedDir(port int) (string, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if s, ok := w.ports[port]; ok {
		return s.dir, true
	}
	return "", false
}

func (w *Watcher) IsAlive(port int) bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if s, ok := w.ports[port]; ok {
		return s.alive
	}
	return false
}

func (w *Watcher) Start() {
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()

		w.poll()

		for {
			select {
			case <-ticker.C:
				w.poll()
			case <-w.quit:
				return
			}
		}
	}()
}

func (w *Watcher) Stop() {
	close(w.quit)
	w.wg.Wait()
}

func (w *Watcher) poll() {
	var actualDirs map[int]string
	if w.dirResolver != nil {
		actualDirs = w.dirResolver()
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	for port, state := range w.ports {
		alive := checkPort(port)
		if alive && state.dir != "" && actualDirs != nil {
			if actual, known := actualDirs[port]; known {
				alive = scanner.DirMatches(actual, state.dir)
			}
		}
		if alive != state.alive || !state.reported {
			state.alive = alive
			state.reported = true
			if w.onChange != nil {
				w.onChange(port, alive)
			}
		}
	}
}

func checkPort(port int) bool {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 200*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}
