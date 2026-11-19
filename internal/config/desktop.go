package config

import (
	"encoding/json"
	"errors"
	"path/filepath"
)

// LoadDesktopContext resolves a captured local terminal without querying the TUI server.
func LoadDesktopContext(raw string) (AppContext, error) {
	var capture struct {
		Machine                                  json.RawMessage
		Space, Tab, Pane, Terminal, Cwd, AppHome string
	}
	if err := json.Unmarshal([]byte(raw), &capture); err != nil {
		return AppContext{}, err
	}
	if string(capture.Machine) != "null" {
		return AppContext{}, errors.New("desktop workflows require a local space (machine: null)")
	}
	if capture.Space == "" || capture.Tab == "" || capture.Pane == "" || capture.Terminal == "" || !filepath.IsAbs(capture.Cwd) || !filepath.IsAbs(capture.AppHome) {
		return AppContext{}, errors.New("desktop workflows require a terminal pane, absolute cwd and app home")
	}
	root := ResolveRepoRoot(capture.Cwd)
	cfg, err := loadConfigLayers(root, filepath.Join(capture.AppHome, "data", "workflows", "config.yaml"))
	return AppContext{RepoRoot: root, Config: cfg, Ctx: InvocationContext{WorkspaceID: capture.Space, TabID: capture.Tab, PaneID: capture.Pane, Cwd: capture.Cwd, DesktopTerminal: capture.Terminal, DesktopHome: capture.AppHome}}, err
}
