package main

import (
	"fmt"
	"os"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mylabel/internal/app"
	"mylabel/locales"
)

func TestMain(m *testing.M) {
	// Keep the run off the developer's real per-user directory (app.New loads
	// the recent-folders file from it, internal/app/recent.go) and off the
	// network (the SAM2 runtime bootstrap), as internal/app's TestMain does.
	os.Setenv("MYLABEL_NO_SAM_BOOTSTRAP", "1")
	userData, err := os.MkdirTemp("", "mylabel-test-userdata-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "mkdir test user data: %v\n", err)
		os.Exit(1)
	}
	mygo.App.SetPath(mygo.PathUserData, userData)
	code := m.Run()
	os.RemoveAll(userData)
	os.Exit(code)
}

// TestFirstFrameBuilds is the smoke test of the app's first frame under
// ui.Tester: app.New() must build a view that shows, no folder being open
// yet, the welcome page (internal/app/welcome.go) in place of the workspace,
// with its own open-folder button. The texts are looked up
// rather than spelled out, so the test holds in whatever language the run
// shows (MYGO_LOCALE).
func TestFirstFrameBuilds(t *testing.T) {
	a := app.New()
	tt := ui.NewTester(a.View, 1280, 800)
	if open := locales.WelcomeOpenFolder(); !tt.HasText(open) {
		t.Fatalf("first frame shows no open-folder button (%q); texts = %v", open, tt.Texts())
	}
	for _, want := range []string{locales.WelcomeTitle(), locales.WelcomeDropHint(), locales.WelcomeRecent()} {
		if !tt.HasText(want) {
			t.Errorf("first frame shows no %q; texts = %v", want, tt.Texts())
		}
	}
	// The category panel belongs to the workspace, which no folder opens.
	if hint := locales.CatPanelEmpty(); tt.HasText(hint) {
		t.Errorf("first frame shows the category panel with no folder open (%q); texts = %v", hint, tt.Texts())
	}
	if tt.HasText("cat1") {
		t.Errorf("a new workspace must not start with default categories; texts = %v", tt.Texts())
	}
}
