package scanner

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// lsofTimeout bounds every lsof invocation so a stuck probe can never hang the
// daemon's routing recompute.
const lsofTimeout = 4 * time.Second

type Service struct {
	Port int
	PID  int
	Dir  string
	Name string
	Type string
}

func ScanPorts() ([]Service, error) {
	ctx, cancel := context.WithTimeout(context.Background(), lsofTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "lsof", "-iTCP", "-sTCP:LISTEN", "-n", "-P", "-F", "pcn").Output()
	if err != nil {
		return nil, err
	}

	var services []Service
	var currentPID int

	for _, line := range strings.Split(string(out), "\n") {
		if len(line) == 0 {
			continue
		}
		switch line[0] {
		case 'p':
			pid, _ := strconv.Atoi(line[1:])
			currentPID = pid
		case 'n':
			addr := line[1:]
			if idx := strings.LastIndex(addr, ":"); idx >= 0 {
				port, _ := strconv.Atoi(addr[idx+1:])
				if port > 0 && strings.HasPrefix(addr, "127.0.0.1") {
					dir := findProcessDir(currentPID)
					name, ptype := DetectProject(dir)
					services = append(services, Service{
						Port: port,
						PID:  currentPID,
						Dir:  dir,
						Name: name,
						Type: ptype,
					})
				}
			}
		}
	}

	seen := make(map[int]bool)
	var unique []Service
	for _, s := range services {
		if !seen[s.Port] {
			seen[s.Port] = true
			unique = append(unique, s)
		}
	}

	return unique, nil
}

// DirMatches reports whether a process working directory (actual) belongs to
// a project rooted at expected: true when they are the same directory or when
// actual is nested inside expected. Symlinks are resolved best-effort so that
// e.g. /tmp and /private/tmp on macOS compare equal.
func DirMatches(actual, expected string) bool {
	if actual == "" || expected == "" {
		return false
	}

	// resolve normalizes symlinks. For a path that does not exist (e.g. a
	// nested dir under a live process cwd), it resolves the nearest existing
	// ancestor and re-appends the remainder, so /var and /private/var style
	// ancestor symlinks still compare equal.
	resolve := func(p string) string {
		p = filepath.Clean(p)
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		rest := ""
		cur := p
		for {
			parent := filepath.Dir(cur)
			if parent == cur {
				return p
			}
			rest = filepath.Join(filepath.Base(cur), rest)
			cur = parent
			if r, err := filepath.EvalSymlinks(cur); err == nil {
				return filepath.Join(r, rest)
			}
		}
	}

	a := resolve(actual)
	e := resolve(expected)

	if a == e {
		return true
	}
	return strings.HasPrefix(a, e+string(filepath.Separator))
}

func findProcessDir(pid int) string {
	ctx, cancel := context.WithTimeout(context.Background(), lsofTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "lsof", "-p", strconv.Itoa(pid), "-Fn", "-d", "cwd").Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "n/") {
			return line[1:]
		}
	}
	return ""
}

func DetectProject(dir string) (name, projectType string) {
	if dir == "" {
		return "", ""
	}

	if data, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
		var pkg struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(data, &pkg) == nil && pkg.Name != "" {
			return pkg.Name, "node"
		}
	}

	if data, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil {
		lines := strings.Split(string(data), "\n")
		if len(lines) > 0 && strings.HasPrefix(lines[0], "module ") {
			mod := strings.TrimPrefix(lines[0], "module ")
			parts := strings.Split(strings.TrimSpace(mod), "/")
			return parts[len(parts)-1], "go"
		}
	}

	if data, err := os.ReadFile(filepath.Join(dir, "Cargo.toml")); err == nil {
		re := regexp.MustCompile(`(?m)^name\s*=\s*"([^"]+)"`)
		if m := re.FindSubmatch(data); len(m) > 1 {
			return string(m[1]), "rust"
		}
	}

	if data, err := os.ReadFile(filepath.Join(dir, "pyproject.toml")); err == nil {
		re := regexp.MustCompile(`(?m)^name\s*=\s*"([^"]+)"`)
		if m := re.FindSubmatch(data); len(m) > 1 {
			return string(m[1]), "python"
		}
	}

	return filepath.Base(dir), ""
}
