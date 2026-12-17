package views

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDemoView(t *testing.T) {
	os.Setenv("EARSHOT_DEMO", "1")
	defer os.Unsetenv("EARSHOT_DEMO")
	a := New()
	tt := ui.NewTester(a.View, 1180, 790)
	if !tt.HasText("Design review — audio pipeline") {
		t.Fatalf("session title missing; texts: %q", tt.Texts())
	}
	if !tt.HasText("Speaker 1") && !tt.HasText("Ada") {
		t.Fatalf("speaker missing; texts: %q", tt.Texts())
	}
}

func TestExportDialog(t *testing.T) {
	os.Setenv("EARSHOT_DEMO", "1")
	defer os.Unsetenv("EARSHOT_DEMO")
	a := New()
	a.ShowExport = true
	tt := ui.NewTester(a.View, 1180, 790)
	if !tt.HasText("Export transcript") {
		t.Fatalf("export dialog missing; texts: %q", tt.Texts())
	}
}
