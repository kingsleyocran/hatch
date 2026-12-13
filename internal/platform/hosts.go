package platform

import "strings"

// hostsMarker tags the hosts-file lines Hatch manages, so edits never touch a
// user's own entries.
const hostsMarker = "# hatch"

// isManagedEntry reports whether line is a Hatch-managed 127.0.0.1 mapping for
// domain (identified by the marker, so unmarked user lines are never matched).
func isManagedEntry(line, domain string) bool {
	if !strings.Contains(line, hostsMarker) {
		return false
	}
	f := strings.Fields(line)
	return len(f) >= 2 && f[0] == "127.0.0.1" && f[1] == domain
}

// hostsWithEntry returns content with a managed 127.0.0.1 mapping for domain
// ensured present. It is idempotent and preserves all existing lines.
func hostsWithEntry(content, domain string) string {
	for _, line := range strings.Split(content, "\n") {
		if isManagedEntry(line, domain) {
			return content
		}
	}
	entry := "127.0.0.1\t" + domain + "\t" + hostsMarker
	if content == "" {
		return entry + "\n"
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return content + entry + "\n"
}

// hostsWithoutEntry returns content with any Hatch-managed mapping for domain
// removed. Unmarked user lines are left untouched.
func hostsWithoutEntry(content, domain string) string {
	lines := strings.Split(content, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if isManagedEntry(line, domain) {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}
