package daemon

import (
	"github.com/kingsleyocran/hatch/internal/project"
	"github.com/kingsleyocran/hatch/internal/scanner"
)

// liveDomains decides which domains should currently be routed, at most one per
// port, from a snapshot of the projects, which ports are listening, and the
// working directory of the process on each port (where known).
//
// Per port: a domain pinned "on" wins (even if its server is down); otherwise,
// if the port is listening, the "auto" domain whose directory matches the
// running process wins. When no auto domain matches and there is more than one
// candidate, nothing is routed rather than guessing wrong. "off" never routes.
func liveDomains(projects []project.Project, listening map[int]bool, actualDirs map[int]string) map[string]bool {
	byPort := map[int][]project.Project{}
	for _, p := range projects {
		byPort[p.Port] = append(byPort[p.Port], p)
	}

	result := map[string]bool{}
	for port, group := range byPort {
		if winner := pickWinner(group, port, listening, actualDirs); winner != "" {
			result[winner] = true
		}
	}
	return result
}

func pickWinner(group []project.Project, port int, listening map[int]bool, actualDirs map[int]string) string {
	for _, p := range group {
		if p.Mode() == "on" {
			return p.Domain
		}
	}

	if !listening[port] {
		return ""
	}

	var candidates []project.Project
	for _, p := range group {
		if p.Mode() == "auto" {
			candidates = append(candidates, p)
		}
	}
	if len(candidates) == 0 {
		return ""
	}

	if actual, known := actualDirs[port]; known {
		for _, p := range candidates {
			if p.Dir != "" && scanner.DirMatches(actual, p.Dir) {
				return p.Domain
			}
		}
	}

	// No directory match (or the process dir is unknown): route only when
	// there is a single candidate, so two same-port domains are never guessed.
	if len(candidates) == 1 {
		return candidates[0].Domain
	}
	return ""
}
