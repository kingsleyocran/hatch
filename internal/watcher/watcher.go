package watcher

import (
	"fmt"
	"net"
	"sync"
	"time"
)

type portState struct {
	alive    bool
	reported bool
}

type Watcher struct {
	mu       sync.RWMutex
	ports    map[int]*portState
	interval time.Duration
	onChange func(port int, alive bool)
	onTick   func()
	quit     chan struct{}
	wg       sync.WaitGroup
}

// New creates a Watcher. onChange fires when a watched port's listening state
// changes. onTick, when non-nil, fires once at the end of every poll regardless
// of change — used to recompute routing even when a shared port keeps listening
// across a project switch. Directory-aware routing lives in the daemon, not here.
func New(interval time.Duration, onChange func(port int, alive bool), onTick func()) *Watcher {
	return &Watcher{
		ports:    make(map[int]*portState),
		interval: interval,
		onChange: onChange,
		onTick:   onTick,
		quit:     make(chan struct{}),
	}
}

// Watch registers a port for liveness polling.
func (w *Watcher) Watch(port int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ports[port] = &portState{}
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
	type change struct {
		port  int
		alive bool
	}
	var changes []change

	w.mu.Lock()
	for port, state := range w.ports {
		alive := checkPort(port)
		if alive != state.alive || !state.reported {
			state.alive = alive
			state.reported = true
			changes = append(changes, change{port, alive})
		}
	}
	w.mu.Unlock()

	for _, c := range changes {
		if w.onChange != nil {
			w.onChange(c.port, c.alive)
		}
	}
	if w.onTick != nil {
		w.onTick()
	}
}

// CheckPort reports whether something is accepting TCP connections on the port.
func CheckPort(port int) bool {
	return checkPort(port)
}

func checkPort(port int) bool {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 200*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}
