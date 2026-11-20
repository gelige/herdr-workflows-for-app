package cli

import (
	"math"
	"os"
	"testing"
	"time"

	"github.com/aorumbayev/herdr-workflows/internal/config"
	"github.com/aorumbayev/herdr-workflows/internal/engine"
)

func TestDesktopLiveSplitPlacement(t *testing.T) {
	if os.Getenv("HWF_DESKTOP_LIVE") != "1" || os.Getenv("HERDR_APP_HOME") == "" {
		t.Skip("requires a disposable desktop window")
	}
	h := desktopHost{config.InvocationContext{DesktopHome: os.Getenv("HERDR_APP_HOME")}}
	root := t.TempDir()
	var space struct{ Space, Terminal string }
	if err := h.do("space.new", map[string]any{"folder": root}, &space); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := h.do("space.close", map[string]any{"id": space.Space, "confirmed": true}, nil); err != nil {
			t.Error(err)
		}
	})
	base, err := h.locateTerminal(space.Terminal)
	if err != nil {
		t.Fatal(err)
	}
	split := func(focus bool, size *int) string {
		t.Helper()
		p, err := h.place(engine.PlaceOpts{Anchor: base.PaneID, Open: "beside", Focus: focus, Size: size, Cwd: root, Argv: []string{"sh"}})
		if err != nil {
			t.Fatal(err)
		}
		return p.PaneID
	}
	sibling := split(true, nil)
	size := 40
	second := split(false, &size)
	focusIs := func(id string) {
		t.Helper()
		got, err := h.selection()
		if got.Pane != id || err != nil {
			t.Fatalf("want focus %s, got %+v (%v)", id, got, err)
		}
	}
	focusIs(sibling)
	for _, pair := range []struct {
		a, b string
		sum  float64
	}{{base.PaneID, second, .5}, {second, sibling, .7}} {
		anchor := base
		anchor.PaneID = pair.a
		deadline := time.Now().Add(2 * time.Second)
		for {
			w, err := h.splitWeight(anchor, pair.b, "row")
			if err == nil && math.Abs(w-pair.sum) <= .0001 {
				break
			}
			if err != nil || time.Now().After(deadline) {
				t.Fatalf("weight sum %s + %s: %f, want %f (%v)", pair.a, pair.b, w, pair.sum, err)
			}
			time.Sleep(30 * time.Millisecond)
		}
	}
	var other struct{ Terminal string }
	if err := h.do("tab.new", map[string]any{"space": space.Space, "folder": root}, &other); err != nil {
		t.Fatal(err)
	}
	visible, err := h.locateTerminal(other.Terminal)
	if err != nil {
		t.Fatal(err)
	}
	split(false, nil)
	focusIs(visible.PaneID)
}

func TestDesktopSplitRejectsConstrainedPair(t *testing.T) {
	bound := 50.0
	tree := desktopNode{Type: "row", Children: []desktopNode{{ID: "a", Max: &bound}, {ID: "b"}}}
	if _, err := tree.pairWeight("a", "b", "row"); err == nil {
		t.Fatal("accepted constrained split")
	}
}
