package cli

import (
	"errors"
	"fmt"
	"time"

	"github.com/aorumbayev/herdr-workflows/internal/engine"
)

type desktopSelection struct {
	Space, Tab string
	Pane       string `json:"focused_pane"`
}

func (h desktopHost) selection() (desktopSelection, error) {
	var selected desktopSelection
	err := h.command(5*time.Second, &selected, "herdr-app", "status")
	return selected, err
}

func (h desktopHost) restoreSplitFocus(before desktopSelection, pane string) error {
	now, err := h.selection()
	if err != nil || now.Space != before.Space || now.Tab != before.Tab || now.Pane != pane {
		return err
	}
	return h.do("pane.focus", map[string]any{"pane": before.Pane}, nil)
}

type desktopNode struct {
	ID, Type string
	Children []desktopNode
	Min, Max *float64
	Hidden   bool
	Size     *struct{ Weight *float64 }
}

func (n desktopNode) weight() (float64, error) {
	if !n.Hidden && n.Min == nil && n.Max == nil {
		if n.Size == nil {
			return 1, nil
		}
		if n.Size.Weight != nil && *n.Size.Weight > 0 {
			return *n.Size.Weight, nil
		}
	}
	return 0, fmt.Errorf("desktop pane %s does not have an unconstrained flexible size", n.ID)
}

func (n desktopNode) pairWeight(old, newPane, axis string) (float64, error) {
	for i, child := range n.Children {
		if n.Type == axis && child.ID == old && i+1 < len(n.Children) && n.Children[i+1].ID == newPane {
			a, err := child.weight()
			if err != nil {
				return 0, err
			}
			b, err := n.Children[i+1].weight()
			return a + b, err
		}
		if w, err := child.pairWeight(old, newPane, axis); w != 0 || err != nil {
			return w, err
		}
	}
	return 0, nil
}

func (h desktopHost) splitWeight(base desktopPane, pane, axis string) (float64, error) {
	request := `{"jsonrpc":"2.0","id":1,"method":"doc.get","params":{"name":"herdr-app"}}` + "\n"
	var reply struct {
		Error  *struct{ Message string }
		Result struct {
			Value struct {
				Spaces []struct {
					ID   string
					Tabs []struct {
						ID   string
						Root desktopNode
					}
				}
			}
		}
	}
	if err := h.commandInput(&request, 2*time.Second, &reply, "hc", "connect"); err != nil {
		return 0, err
	}
	if reply.Error != nil {
		return 0, errors.New(reply.Error.Message)
	}
	for _, s := range reply.Result.Value.Spaces {
		if s.ID == base.WorkspaceID {
			for _, tab := range s.Tabs {
				if tab.ID == base.TabID {
					return tab.Root.pairWeight(base.PaneID, pane, axis)
				}
			}
		}
	}
	return 0, nil
}

func (h desktopHost) resizeSplit(base desktopPane, pane, direction string, size int) error {
	axis := "row"
	if direction == "down" {
		axis = "column"
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		w, err := h.splitWeight(base, pane, axis)
		if err != nil {
			return err
		}
		if w > 0 {
			first := w * engine.SizeToFirstRatio(size)
			if err := h.do("layout.resize", map[string]any{"id": base.PaneID, "weight": first}, nil); err != nil {
				return err
			}
			return h.do("layout.resize", map[string]any{"id": pane, "weight": w - first}, nil)
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("desktop layout does not show split pair %s and %s", base.PaneID, pane)
		}
		time.Sleep(30 * time.Millisecond)
	}
}
