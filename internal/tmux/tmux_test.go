package tmux

import "testing"

func TestSessionize(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"foo.bar", "foo_bar"},
		{"foo", "foo"},
		{"a.b.c", "a_b_c"},
		{"nodots", "nodots"},
	}
	for _, tt := range tests {
		if got := Sessionize(tt.in); got != tt.want {
			t.Errorf("Sessionize(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestTargetWindow(t *testing.T) {
	tests := []struct {
		session, window, want string
	}{
		{"my-session", "kustomize-sync.nvim", "=my-session:kustomize-sync?nvim"},
		{"my-session", "foo", "=my-session:=foo"},
		{"my-session", "foo.bar.baz", "=my-session:foo?bar?baz"},
		{"another_session", "dot.", "=another_session:dot?"},
		{"sess", ".dot", "=sess:?dot"},
	}
	for _, tt := range tests {
		t.Run(tt.window, func(t *testing.T) {
			if got := targetWindow(tt.session, tt.window); got != tt.want {
				t.Errorf("targetWindow(%q, %q) = %q, want %q", tt.session, tt.window, got, tt.want)
			}
		})
	}
}

func TestParseClient(t *testing.T) {
	tests := []struct {
		name, in                  string
		session, window, lastSess string
	}{
		{"full", "work\tapi\thome\n", "work", "api", "home"},
		{"no last session", "work\tapi\t\n", "work", "api", ""},
		{"tab in window name stays in last field", "work\tapi\thome\textra", "work", "api", "home\textra"},
		{"malformed", "work\n", "", "", ""},
		{"empty", "", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, w, l := parseClient(tt.in)
			if s != tt.session || w != tt.window || l != tt.lastSess {
				t.Errorf("parseClient(%q) = %q, %q, %q; want %q, %q, %q", tt.in, s, w, l, tt.session, tt.window, tt.lastSess)
			}
		})
	}
}

func TestAddWindow(t *testing.T) {
	ts := State{Sessions: map[string]bool{}, Windows: map[string]bool{}, ActiveWindow: map[string]string{}, Bells: map[string]bool{}}
	for _, line := range []string{"10grp/api", "01grp/web", "00solo/zsh", "11solo/vim.x", "", "1"} {
		ts.addWindow(line)
	}
	if !ts.Windows["grp/web"] || !ts.Sessions["solo"] {
		t.Errorf("windows/sessions not recorded: %v %v", ts.Windows, ts.Sessions)
	}
	if ts.ActiveWindow["grp"] != "api" || ts.ActiveWindow["solo"] != "vim.x" {
		t.Errorf("ActiveWindow = %v", ts.ActiveWindow)
	}
	want := map[string]bool{"grp/web": true, "grp": true, "solo/vim.x": true, "solo": true}
	if len(ts.Bells) != len(want) {
		t.Errorf("Bells = %v, want %v", ts.Bells, want)
	}
	for k := range want {
		if !ts.Bells[k] {
			t.Errorf("Bells missing %q", k)
		}
	}
}
