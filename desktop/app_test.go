package main

import (
	"reflect"
	"testing"
)

func TestFilterUnmappedPorts(t *testing.T) {
	cases := []struct {
		name      string
		scanned   []PortInfo
		mapped    []DomainInfo
		wantPorts []int
	}{
		{
			name:      "active match hidden",
			scanned:   []PortInfo{{Port: 3000, Dir: "/p/a"}},
			mapped:    []DomainInfo{{Port: 3000, Dir: "/p/a"}},
			wantPorts: nil,
		},
		{
			name:      "mismatch kept",
			scanned:   []PortInfo{{Port: 3000, Dir: "/p/b"}},
			mapped:    []DomainInfo{{Port: 3000, Dir: "/p/a"}},
			wantPorts: []int{3000},
		},
		{
			name:      "unmapped kept",
			scanned:   []PortInfo{{Port: 5173, Dir: "/p/c"}},
			mapped:    nil,
			wantPorts: []int{5173},
		},
		{
			name:      "unknown dir hidden",
			scanned:   []PortInfo{{Port: 3000, Dir: ""}},
			mapped:    []DomainInfo{{Port: 3000, Dir: "/p/a"}},
			wantPorts: nil,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := filterUnmappedPorts(c.scanned, c.mapped)
			var gotPorts []int
			for _, p := range got {
				gotPorts = append(gotPorts, p.Port)
			}
			if !reflect.DeepEqual(gotPorts, c.wantPorts) {
				t.Errorf("ports = %v, want %v", gotPorts, c.wantPorts)
			}
		})
	}
}
