package platform

import (
	"strings"
	"testing"
)

func TestHostsWithEntryAddsManagedLine(t *testing.T) {
	out := hostsWithEntry("", "myapp.test")
	if !strings.Contains(out, "127.0.0.1") || !strings.Contains(out, "myapp.test") || !strings.Contains(out, hostsMarker) {
		t.Errorf("entry not added: %q", out)
	}
}

func TestHostsWithEntryIsIdempotent(t *testing.T) {
	once := hostsWithEntry("", "myapp.test")
	twice := hostsWithEntry(once, "myapp.test")
	if once != twice {
		t.Errorf("adding twice changed content:\n%q\nvs\n%q", once, twice)
	}
	if strings.Count(twice, "myapp.test") != 1 {
		t.Errorf("duplicate entry: %q", twice)
	}
}

func TestHostsWithEntryPreservesExisting(t *testing.T) {
	existing := "127.0.0.1\tlocalhost\n255.255.255.255\tbroadcasthost\n"
	out := hostsWithEntry(existing, "myapp.test")
	if !strings.Contains(out, "localhost") || !strings.Contains(out, "broadcasthost") {
		t.Errorf("existing lines lost: %q", out)
	}
	if !strings.Contains(out, "myapp.test") {
		t.Errorf("new entry missing: %q", out)
	}
}

func TestHostsWithoutEntryRemovesOnlyManaged(t *testing.T) {
	content := hostsWithEntry("127.0.0.1\tlocalhost\n", "a.test")
	content = hostsWithEntry(content, "b.test")
	out := hostsWithoutEntry(content, "a.test")
	if strings.Contains(out, "a.test") {
		t.Errorf("a.test not removed: %q", out)
	}
	if !strings.Contains(out, "b.test") {
		t.Errorf("b.test wrongly removed: %q", out)
	}
	if !strings.Contains(out, "localhost") {
		t.Errorf("unmanaged localhost line removed: %q", out)
	}
}

func TestHostsWithoutEntryLeavesUnmarkedUserLines(t *testing.T) {
	// A user's own line for the same domain, without our marker, must be left alone.
	content := "127.0.0.1\tmyapp.test\n"
	out := hostsWithoutEntry(content, "myapp.test")
	if !strings.Contains(out, "myapp.test") {
		t.Errorf("removed a user line we do not manage: %q", out)
	}
}

func TestHostsWithoutEntryAbsentIsNoop(t *testing.T) {
	content := "127.0.0.1\tlocalhost\n"
	if out := hostsWithoutEntry(content, "nope.test"); out != content {
		t.Errorf("removing absent domain changed content: %q", out)
	}
}
