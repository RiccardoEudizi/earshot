// Earshot transcribes the system audio, with speaker diarization, on this
// computer. The interface is MyGo's native UI, written in Go and drawn on
// the GPU.
package main

import (
	"embed"
	"log"
	"os"
	"time"

	"earshot/internal/views"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/fonts/*.ttf
var fonts embed.FS

func registerFonts() {
	for _, name := range []string{
		"assets/fonts/GeistMono-Regular.ttf",
		"assets/fonts/GeistMono-Medium.ttf",
		"assets/fonts/GeistMono-SemiBold.ttf",
		"assets/fonts/GeistMono-Bold.ttf",
		"assets/fonts/GeistMono-Italic.ttf",
	} {
		data, err := fonts.ReadFile(name)
		if err != nil {
			log.Fatal(err)
		}
		if err := ui.RegisterFont(data, "Geist Mono"); err != nil {
			log.Fatalf("register %s: %v", name, err)
		}
	}
}

func main() {
	registerFonts()

	app := views.New()
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:          "Earshot",
			Width:          1180,
			Height:         790,
			MinWidth:       920,
			MinHeight:      580,
			TitleBarStyle:  mygo.TitleBarHiddenInset,
			TitleBarHeight: 52,
			Vibrancy:       mygo.VibrancySidebar,
			StateKey:       "main",
			Content:        ui.View(app.View),
		})
		app.Start(win)
		app.HandleQuit(win)
		app.SyncTheme()
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Label: "File", Submenu: []*mygo.MenuItem{
				{Label: "New Session", Accelerator: "CmdOrCtrl+R", Click: func(*mygo.MenuItem, *mygo.Window) { app.ToggleRecord() }},
				{Label: "Export Transcript…", Accelerator: "CmdOrCtrl+E", Click: func(*mygo.MenuItem, *mygo.Window) { app.OpenExport() }},
				mygo.Separator(),
				{Role: mygo.RoleClose},
			}},
			{Role: mygo.RoleEditMenu},
			{Label: "View", Submenu: []*mygo.MenuItem{
				{Label: "Speakers…", Accelerator: "CmdOrCtrl+Shift+S", Click: func(*mygo.MenuItem, *mygo.Window) { app.OpenSpeakers() }},
				{Label: "Settings…", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) { app.OpenSettings() }},
				mygo.Separator(),
				{Role: mygo.RoleToggleFullScreen},
			}},
			{Role: mygo.RoleWindowMenu},
		}))
		if out := os.Getenv("EARSHOT_CAPTURE"); out != "" {
			win.Show()
			win.Focus()
			delay := 1500 * time.Millisecond
			if v := os.Getenv("EARSHOT_CAPTURE_AFTER"); v != "" {
				if d, err := time.ParseDuration(v); err == nil {
					delay = d
				}
			}
			time.AfterFunc(delay, func() {
				data, err := win.CapturePage()
				if err != nil {
					log.Printf("capture: %v", err)
				} else if err := os.WriteFile(out, data, 0o644); err != nil {
					log.Printf("write capture: %v", err)
				}
				os.Exit(0)
			})
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
