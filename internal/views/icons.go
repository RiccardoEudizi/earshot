package views

import "github.com/egoist/mygo/ui"

func svg(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	iconPlus   = svg(`<path d="M8 3.5v9M3.5 8h9"/>`)
	iconExport = svg(`<path d="M8 2.5v7.5M5 7l3 3 3-3M3 12.5h10"/>`)
	iconPlay   = svg(`<path d="M5.5 3.8v8.4L12 8z" fill="currentColor" stroke="none"/>`)
	iconPause  = svg(`<path d="M5.4 3.6v8.8M10.6 3.6v8.8" stroke-width="2"/>`)
	iconSystem = svg(`<rect x="2" y="3" width="12" height="8" rx="1.5"/><path d="M5.5 13.5h5"/>`)
	iconMic    = svg(`<rect x="5.7" y="2" width="4.6" height="7.4" rx="2.3"/><path d="M3.8 7.6a4.2 4.2 0 0 0 8.4 0M8 12v2"/>`)
	iconGear   = svg(`<path d="M2.5 4.5h6M11.5 4.5h2M2.5 8h2M7.5 8h6M2.5 11.5h7M12.5 11.5h1"/><circle cx="9.5" cy="4.5" r="1.5"/><circle cx="5.5" cy="8" r="1.5"/><circle cx="10.5" cy="11.5" r="1.5"/>`)
	iconRefine = svg(`<circle cx="5" cy="5.5" r="2"/><path d="M2.2 13c0-1.7 1.3-2.8 2.8-2.8s2.8 1.1 2.8 2.8"/><path d="M9.8 5.5h2.2M13 3.4l1-1M13 7.6l1 1M11 2.4l.4-1.2M11 8.6l.4 1.2"/>`)
	iconSpark  = svg(`<path d="M8 1.6l1.2 5.2L14.4 8l-5.2 1.2L8 14.4l-1.2-5.2L1.6 8l5.2-1.2z" fill="currentColor" stroke="none"/>`)
)
