package tmux

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type State struct {
	Sessions      map[string]bool
	Windows       map[string]bool   // "session/window" → exists
	ActiveWindow  map[string]string // session → its current window
	Bells         map[string]bool   // "session/window" and "session" → bell flag set
	Current       string            // empty outside tmux
	CurrentWindow string
	Last          string
}

func LoadState() State {
	ts := State{
		Sessions:     map[string]bool{},
		Windows:      map[string]bool{},
		ActiveWindow: map[string]string{},
		Bells:        map[string]bool{},
	}
	out, err := tmuxOutput("list-windows", "-a", "-F", windowFormat)
	if err != nil {
		return ts
	}
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		ts.addWindow(sc.Text())
	}
	if os.Getenv("TMUX") != "" {
		if out, err := tmuxOutput("display-message", "-p", clientFormat); err == nil {
			ts.Current, ts.CurrentWindow, ts.Last = parseClient(string(out))
		}
	}
	return ts
}

const windowFormat = "#{window_active}#{window_bell_flag}#{session_name}/#{window_name}"

// addWindow records one windowFormat line: two flag digits, then session/window.
func (ts *State) addWindow(line string) {
	if len(line) < 3 {
		return
	}
	active, bell, entry := line[0] == '1', line[1] == '1', line[2:]
	session, window, ok := strings.Cut(entry, "/")
	if !ok {
		return
	}
	ts.Windows[entry] = true
	ts.Sessions[session] = true
	if active {
		ts.ActiveWindow[session] = window
	}
	if bell {
		ts.Bells[entry] = true
		ts.Bells[session] = true
	}
}

const clientFormat = "#{session_name}\t#{window_name}\t#{client_last_session}"

func parseClient(out string) (session, window, last string) {
	p := strings.SplitN(strings.TrimRight(out, "\r\n"), "\t", 3)
	if len(p) != 3 {
		return "", "", ""
	}
	return p[0], p[1], p[2]
}

// KillSession kills the named session. If the client is attached to it, the
// client is moved to another session first so it isn't detached.
func (s State) KillSession(name string) error {
	if name == s.Current {
		if tmuxRun("switch-client", "-l") != nil {
			_ = tmuxRun("switch-client", "-n")
		}
	}
	return tmuxRun("kill-session", "-t", exact(name))
}

// HandleSelection creates or switches to the appropriate tmux session for the given path.
// root is the Candidate.Root for the selected path: a direct child of root gets a flat
// session (no window), a nested path gets a window within its parent's session.
// session names the tmux session; empty means the project directory's name.
func HandleSelection(selected, root, session string) error {
	var projectDir string
	var isRepo bool

	if root != "" && filepath.Dir(selected) == root {
		projectDir = selected
		isRepo = false
	} else {
		projectDir = filepath.Dir(selected)
		isRepo = true
	}

	sessionName := session
	if sessionName == "" {
		sessionName = Sessionize(filepath.Base(projectDir))
	}

	if !hasSession(sessionName) {
		// Create session with projectDir as root so user-created windows inherit it.
		if err := newSession(sessionName, projectDir, ""); err != nil {
			return fmt.Errorf("new session: %w", err)
		}
		if isRepo {
			// kill the initial window so only the repo window remains.
			if err := newWindow(sessionName, selected); err != nil {
				return fmt.Errorf("open window: %w", err)
			}
			_ = tmuxRun("kill-window", "-t", exact(sessionName)+":^")
		}
		return switchTo(sessionName)
	}

	if isRepo {
		if err := openRepoWindow(sessionName, selected); err != nil {
			return fmt.Errorf("open window: %w", err)
		}
	}

	return switchTo(sessionName)
}

// Sessionize maps a directory name to a valid tmux session name.
// Shared with candidate matching so active-session lookups stay in sync.
func Sessionize(name string) string {
	return strings.ReplaceAll(name, ".", "_")
}

// exact prefixes a session name with "=" so tmux matches it exactly
// instead of falling back to prefix matching.
func exact(session string) string {
	return "=" + session
}

// targetWindow returns a tmux target path.
// If the window name has a dot, we replace it with '?' to stop tmux
// from splitting the name as window.pane. We can't use '=' because it
// disables wildcards.
func targetWindow(session, window string) string {
	if strings.Contains(window, ".") {
		searchTarget := strings.ReplaceAll(window, ".", "?")
		return exact(session) + ":" + searchTarget
	}
	return exact(session) + ":=" + window
}

func hasSession(name string) bool {
	return exec.Command("tmux", "has-session", "-t", exact(name)).Run() == nil
}

func KillWindow(session, window string) error {
	return tmuxRun("kill-window", "-t", targetWindow(session, window))
}

func newSession(session, startDir, windowName string) error {
	args := []string{"new-session", "-ds", session, "-c", startDir}
	if windowName != "" {
		args = append(args, "-n", windowName)
	}
	return tmuxRun(args...)
}

func openRepoWindow(session, repoPath string) error {
	windowName := filepath.Base(repoPath)
	if err := tmuxRun("select-window", "-t", targetWindow(session, windowName)); err != nil {
		return newWindow(session, repoPath)
	}
	return nil
}

func newWindow(session, path string) error {
	return tmuxRun("new-window", "-a", "-t", exact(session)+":{end}", "-n", filepath.Base(path), "-c", path)
}

// switchTo is a variable so tests can run without an attached client.
var switchTo = func(session string) error {
	if os.Getenv("TMUX") == "" {
		cmd := exec.Command("tmux", "attach-session", "-t", exact(session))
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	return tmuxRun("switch-client", "-t", exact(session))
}

func tmuxRun(args ...string) error {
	return exec.Command("tmux", args...).Run()
}

func tmuxOutput(args ...string) ([]byte, error) {
	return exec.Command("tmux", args...).Output()
}
