package daemon

import (
	"reflect"
	"sort"
	"testing"

	"github.com/kingsleyocran/hatch/internal/project"
)

func routed(m map[string]bool) []string {
	var out []string
	for d, ok := range m {
		if ok {
			out = append(out, d)
		}
	}
	sort.Strings(out)
	return out
}

func TestLiveDomains(t *testing.T) {
	tests := []struct {
		name       string
		projects   []project.Project
		listening  map[int]bool
		actualDirs map[int]string
		want       []string
	}{
		{
			name:      "single auto listening routes",
			projects:  []project.Project{{Domain: "a.test", Port: 3000, Dir: "/a"}},
			listening: map[int]bool{3000: true},
			want:      []string{"a.test"},
		},
		{
			name:      "single auto not listening does not route",
			projects:  []project.Project{{Domain: "a.test", Port: 3000, Dir: "/a"}},
			listening: map[int]bool{3000: false},
			want:      nil,
		},
		{
			name: "two auto same port routes the dir match",
			projects: []project.Project{
				{Domain: "a.test", Port: 3000, Dir: "/a"},
				{Domain: "b.test", Port: 3000, Dir: "/b"},
			},
			listening:  map[int]bool{3000: true},
			actualDirs: map[int]string{3000: "/b"},
			want:       []string{"b.test"},
		},
		{
			name: "two auto same port no dir match routes none",
			projects: []project.Project{
				{Domain: "a.test", Port: 3000, Dir: "/a"},
				{Domain: "b.test", Port: 3000, Dir: "/b"},
			},
			listening:  map[int]bool{3000: true},
			actualDirs: map[int]string{3000: "/c"},
			want:       nil,
		},
		{
			name: "two auto same port unknown dir routes none",
			projects: []project.Project{
				{Domain: "a.test", Port: 3000, Dir: "/a"},
				{Domain: "b.test", Port: 3000, Dir: "/b"},
			},
			listening: map[int]bool{3000: true},
			want:      nil,
		},
		{
			name: "on wins even when not listening",
			projects: []project.Project{
				{Domain: "a.test", Port: 3000, Dir: "/a", State: "on"},
				{Domain: "b.test", Port: 3000, Dir: "/b"},
			},
			listening: map[int]bool{3000: false},
			want:      []string{"a.test"},
		},
		{
			name: "on beats a listening auto sibling",
			projects: []project.Project{
				{Domain: "a.test", Port: 3000, Dir: "/a", State: "on"},
				{Domain: "b.test", Port: 3000, Dir: "/b"},
			},
			listening:  map[int]bool{3000: true},
			actualDirs: map[int]string{3000: "/b"},
			want:       []string{"a.test"},
		},
		{
			name: "off never routes even with dir match",
			projects: []project.Project{
				{Domain: "a.test", Port: 3000, Dir: "/a", State: "off"},
			},
			listening:  map[int]bool{3000: true},
			actualDirs: map[int]string{3000: "/a"},
			want:       nil,
		},
		{
			name:      "empty-dir auto sole candidate routes when listening",
			projects:  []project.Project{{Domain: "a.test", Port: 3000, Dir: ""}},
			listening: map[int]bool{3000: true},
			want:      []string{"a.test"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := routed(liveDomains(tt.projects, tt.listening, tt.actualDirs))
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("liveDomains routed = %v, want %v", got, tt.want)
			}
		})
	}
}
