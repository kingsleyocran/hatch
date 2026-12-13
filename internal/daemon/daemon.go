package daemon

import (
	"crypto/tls"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/kingsleyocran/hatch/internal/config"
	hdns "github.com/kingsleyocran/hatch/internal/dns"
	"github.com/kingsleyocran/hatch/internal/platform"
	"github.com/kingsleyocran/hatch/internal/project"
	"github.com/kingsleyocran/hatch/internal/proxy"
	"github.com/kingsleyocran/hatch/internal/scanner"
	htls "github.com/kingsleyocran/hatch/internal/tls"
	"github.com/kingsleyocran/hatch/internal/watcher"
)

type Daemon struct {
	cfg      *config.Config
	store    *project.Store
	sockPath string
	certsDir string

	resolver    *hdns.Resolver
	proxy       *proxy.Manager
	watcher     *watcher.Watcher
	plat        platform.Platform
	dirResolver func() map[int]string
	server      *Server

	mu        sync.Mutex
	routeMu   sync.Mutex
	running   bool
	startTime time.Time
}

func NewDaemon(cfg *config.Config, store *project.Store, sockPath string) *Daemon {
	d := &Daemon{
		cfg:      cfg,
		store:    store,
		sockPath: sockPath,
		certsDir: cfg.CertsDir(),
		resolver: hdns.New(),
		proxy:    proxy.New(),
		plat:     platform.Current(),
	}

	// dirResolver maps each listening port to the working directory of the
	// process holding it. Ports whose cwd cannot be determined are omitted,
	// so the watcher falls back to listening-only liveness for them.
	d.dirResolver = func() map[int]string {
		m := map[int]string{}
		svcs, err := scanner.ScanPorts()
		if err != nil {
			return m
		}
		for _, s := range svcs {
			if s.Dir == "" {
				continue
			}
			if _, ok := m[s.Port]; !ok {
				m[s.Port] = s.Dir
			}
		}
		return m
	}

	d.watcher = watcher.New(2*time.Second, func(port int, alive bool) {
		d.proxy.SetPortStatus(port, alive)
	}, func() {
		d.applyRoutes()
	})

	return d
}

// snapshot captures the current projects, which of their ports are listening,
// and the working directory of the process on each port (where known).
//
// The directory scan (lsof) only runs when some port is contested by more than
// one domain — that is the only case where routing needs to know which folder
// the running process belongs to. With at most one domain per port, the sole
// candidate is routed from its listening state alone, so the scan is skipped.
func (d *Daemon) snapshot() ([]project.Project, map[int]bool, map[int]string) {
	projects := d.store.List()
	listening := map[int]bool{}
	perPort := map[int]int{}
	for _, p := range projects {
		if _, done := listening[p.Port]; !done {
			listening[p.Port] = watcher.CheckPort(p.Port)
		}
		perPort[p.Port]++
	}

	actualDirs := map[int]string{}
	for _, n := range perPort {
		if n > 1 {
			actualDirs = d.dirResolver()
			break
		}
	}
	return projects, listening, actualDirs
}

// applyRoutes recomputes the single live domain per port and reconciles the
// proxy's route table to match: live domains gain a route (if absent), everyone
// else loses theirs. Idempotent and safe to call on every watcher tick.
func (d *Daemon) applyRoutes() {
	d.routeMu.Lock()
	defer d.routeMu.Unlock()

	projects, listening, actualDirs := d.snapshot()
	live := liveDomains(projects, listening, actualDirs)

	current := map[string]bool{}
	for _, dmn := range d.proxy.Routes() {
		current[dmn] = true
	}

	for _, p := range projects {
		switch {
		case live[p.Domain] && !current[p.Domain]:
			d.proxy.AddRouteHTTPS(p.Domain, p.Port, p.HTTPS)
		case !live[p.Domain] && current[p.Domain]:
			d.proxy.RemoveRoute(p.Domain)
		}
		if live[p.Domain] {
			d.proxy.SetPortStatus(p.Port, listening[p.Port])
		}
	}
}

func (d *Daemon) Start() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.running {
		return fmt.Errorf("daemon already running")
	}

	dnsAddr := fmt.Sprintf("127.0.0.1:%d", d.cfg.DNSPort)
	if err := d.resolver.Start(dnsAddr); err != nil {
		return fmt.Errorf("start DNS resolver: %w", err)
	}

	proxyAddr := fmt.Sprintf("127.0.0.1:%d", d.cfg.DaemonPort)
	if err := d.proxy.Start(proxyAddr); err != nil {
		d.resolver.Stop()
		return fmt.Errorf("start proxy: %w", err)
	}

	if htls.CAExists(config.Dir()) {
		if _, _, err := htls.LoadCA(config.Dir()); err == nil {
			getCert := func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
				cert, err := htls.LoadCert(d.certsDir, hello.ServerName)
				if err != nil {
					return nil, err
				}
				return &cert, nil
			}
			httpsAddr := fmt.Sprintf("127.0.0.1:%d", d.cfg.HTTPSPort)
			if err := d.proxy.StartTLS(httpsAddr, getCert); err != nil {
				fmt.Fprintf(os.Stderr, "warning: HTTPS listener failed to start: %v\n", err)
			}
		}
	}

	for _, p := range d.store.List() {
		d.resolver.AddDomain(p.Domain)
		d.watcher.Watch(p.Port)
	}
	d.applyRoutes()

	d.watcher.Start()

	d.server = NewServer(d, d.sockPath)
	if err := d.server.Start(); err != nil {
		d.watcher.Stop()
		d.proxy.Stop()
		d.resolver.Stop()
		return fmt.Errorf("start API server: %w", err)
	}

	d.running = true
	d.startTime = time.Now()
	return nil
}

func (d *Daemon) Stop() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if !d.running {
		return nil
	}

	d.server.Stop()
	d.watcher.Stop()
	d.proxy.StopTLS()
	d.proxy.Stop()
	d.resolver.Stop()

	d.running = false
	return nil
}

func (d *Daemon) Running() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.running
}

func (d *Daemon) handleRequest(req Request) Response {
	switch req.Action {
	case ActionPing:
		return Response{OK: true, Message: "pong"}

	case ActionAdd:
		p := project.Project{
			Dir:     req.Dir,
			Domain:  req.Domain,
			Port:    req.Port,
			HTTPS:   req.HTTPS,
			Created: time.Now(),
		}
		if err := d.store.Add(p); err != nil {
			return Response{OK: false, Message: err.Error()}
		}
		if err := d.store.Save(); err != nil {
			return Response{OK: false, Message: err.Error()}
		}
		d.resolver.AddDomain(req.Domain)
		if err := d.plat.AddHostEntry(req.Domain); err != nil {
			fmt.Fprintf(os.Stderr, "warning: add host entry for %s: %v\n", req.Domain, err)
		}
		d.watcher.Watch(req.Port)

		if req.HTTPS && htls.CAExists(config.Dir()) {
			ca, caKey, err := htls.LoadCA(config.Dir())
			if err == nil {
				if err := htls.GenerateCert(req.Domain, d.certsDir, ca, caKey); err != nil {
					return Response{OK: false, Message: fmt.Sprintf("generate cert for %s: %s", req.Domain, err)}
				}
			}
		}

		d.applyRoutes()

		proto := "http"
		if req.HTTPS {
			proto = "https"
		}
		return Response{OK: true, Message: fmt.Sprintf("mapped %s → localhost:%d (%s)", req.Domain, req.Port, proto)}

	case ActionRemove:
		p, err := d.store.FindByDomain(req.Domain)
		if err != nil {
			return Response{OK: false, Message: err.Error()}
		}
		d.resolver.RemoveDomain(req.Domain)
		if err := d.plat.RemoveHostEntry(req.Domain); err != nil {
			fmt.Fprintf(os.Stderr, "warning: remove host entry for %s: %v\n", req.Domain, err)
		}
		d.proxy.RemoveRoute(req.Domain)
		if err := d.store.Remove(req.Domain); err != nil {
			return Response{OK: false, Message: err.Error()}
		}
		d.store.Save()
		// Only stop watching the port once no remaining domain maps to it, so
		// removing one of several domains sharing a port keeps it watched.
		if len(d.store.FindByPort(p.Port)) == 0 {
			d.watcher.Unwatch(p.Port)
		}
		d.applyRoutes()
		return Response{OK: true, Message: fmt.Sprintf("removed %s", req.Domain)}

	case ActionSetState:
		if err := d.store.SetState(req.Domain, req.State); err != nil {
			return Response{OK: false, Message: err.Error()}
		}
		if err := d.store.Save(); err != nil {
			return Response{OK: false, Message: err.Error()}
		}
		d.applyRoutes()
		return Response{OK: true, Message: fmt.Sprintf("%s set to %s", req.Domain, req.State)}

	case ActionList:
		projects, listening, actualDirs := d.snapshot()
		live := liveDomains(projects, listening, actualDirs)
		var statuses []ProjectStatus
		for _, p := range projects {
			statuses = append(statuses, ProjectStatus{
				Domain: p.Domain,
				Port:   p.Port,
				Dir:    p.Dir,
				Alive:  listening[p.Port],
				HTTPS:  p.HTTPS,
				State:  p.Mode(),
				Active: live[p.Domain],
			})
		}
		return Response{OK: true, Projects: statuses}

	case ActionStatus:
		projects, listening, actualDirs := d.snapshot()
		live := liveDomains(projects, listening, actualDirs)
		return Response{
			OK: true,
			Status: &DaemonStatus{
				Running:     true,
				Uptime:      time.Since(d.startTime).Truncate(time.Second).String(),
				DomainCount: len(projects),
				ActiveCount: len(live),
			},
		}

	case ActionStop:
		go d.Stop()
		return Response{OK: true, Message: "daemon stopping"}

	default:
		return Response{OK: false, Message: fmt.Sprintf("unknown action: %s", req.Action)}
	}
}
