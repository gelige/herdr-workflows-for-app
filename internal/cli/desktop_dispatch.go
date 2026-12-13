package cli

import (
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/aorumbayev/herdr-workflows/internal/engine"
)

func (h desktopHost) postNotification(params map[string]any) (map[string]any, error) {
	title, _ := params["title"].(string)
	body, _ := params["body"].(string)
	args := []string{"notify-send", "--app-name=Herdr", "--", title, body}
	if runtime.GOOS == "darwin" {
		args = []string{"osascript", "-e", "on run argv", "-e", "display notification (item 2 of argv) with title (item 1 of argv)", "-e", "end run", "--", title, body}
	}
	if err := h.command(10*time.Second, nil, args...); err != nil {
		return nil, err
	}
	return map[string]any{"type": "notification_show"}, nil
}

func (h desktopHost) startInShell(params map[string]any) (map[string]any, error) {
	id, _ := params["pane_id"].(string)
	p, err := h.locate(id)
	if err != nil {
		return nil, err
	}
	if id != p.PaneID {
		return nil, fmt.Errorf("no local desktop pane_id %q", id)
	}
	t, err := h.get(p, 5*time.Second)
	if err != nil {
		return nil, err
	}
	fg := t.Foreground
	if t.PID == 0 || fg.PID != t.PID || t.Status.App != "" || len(fg.Argv) != 1 || !slices.Contains([]string{"bash", "sh", "zsh", "dash"}, strings.TrimPrefix(filepath.Base(fg.Argv[0]), "-")) {
		return nil, fmt.Errorf("desktop pane %s does not have an available POSIX shell", id)
	}
	kind, _ := params["kind"].(string)
	if kind == "" || strings.HasPrefix(kind, "-") || strings.Contains(kind, "=") {
		return nil, fmt.Errorf("invalid desktop agent executable %q", kind)
	}
	argv := []string{kind}
	switch args := params["args"].(type) {
	case nil:
	case []any:
		for _, arg := range args {
			s, ok := arg.(string)
			if !ok {
				return nil, fmt.Errorf("desktop agent arguments must be strings")
			}
			argv = append(argv, s)
		}
	case []string:
		argv = append(argv, args...)
	default:
		return nil, fmt.Errorf("desktop agent arguments must be strings")
	}
	line := "command env " + engine.QuoteArgvForShell(argv)
	if strings.IndexFunc(line, unicode.IsControl) >= 0 {
		return nil, fmt.Errorf("desktop agent command contains a terminal control character")
	}
	if err := h.command(15*time.Second, nil, "hc", "send", "--", p.Terminal, line); err != nil {
		return nil, err
	}
	return map[string]any{"type": "agent_started", "argv": argv, "agent": map[string]any{"pane_id": id, "tab_id": p.TabID, "workspace_id": p.WorkspaceID, "terminal_id": p.Terminal}}, nil
}
