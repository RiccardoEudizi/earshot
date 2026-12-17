package views

import (
	"fmt"
	"math"
	"time"

	"earshot/internal/models"
	"earshot/internal/session"

	"github.com/egoist/mygo/ui"
)

func (a *App) sidebar(c *ui.Context, bar ui.TitleBar) {
	side := ui.Column(c).Width(268).Shrink(0).AlignItems(ui.Stretch)
	if !c.Vibrancy() {
		side.Background(a.p.sidebar)
	}
	side.Children(func() {
		// Wordmark, in the room the window controls take.
		h := max32(bar.Height, 52)
		ui.Row(c).Height(h).Shrink(0).Padding(0, 14, 0, max32(14, bar.Left+10)).
			AlignItems(ui.Center).DragWindow().Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(8, 8).Radius(999).Background(a.p.accent)
				ui.Text(c, "EARSHOT").FontSize(10.5).FontWeight(600).LetterSpacing(2.1).
					TextColor(a.p.text).SingleLine()
			})
		})

		ui.Column(c).Padding(0, 12, 0, 12).Gap(10).Children(func() {
			a.newSessionButton(c)
			ui.SearchField(c, &a.Query).Height(30).FontSize(12)
		})

		// Sessions, grouped by day.
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Padding(4, 8, 8, 8).Gap(1).Children(func() {
				last := ""
				shown := 0
				for _, s := range a.filtered() {
					group := session.Ago(s.Started)
					if group != last {
						last = group
						ui.Box(c).Height(1)
						ui.Row(c).Padding(8, 9, 2, 9).Children(func() {
							labelStyle(c, group)
						})
					}
					a.sessionRow(c, s)
					shown++
				}
				if shown == 0 {
					ui.Column(c).Padding(8, 10).Gap(4).Children(func() {
						if len(a.Sessions) == 0 {
							metaStyle(c, "No sessions yet")
							ui.Text(c, "Press record to start.").FontSize(sizeSmall).TextColor(a.p.faint)
						} else {
							metaStyle(c, "No sessions match")
							ui.Text(c, a.Query).FontSize(sizeSmall).TextColor(a.p.faint).SingleLine()
						}
					})
				}
			})
		})

		// Model and storage.
		ui.Column(c).Shrink(0).Padding(10, 14).Gap(6).
			BorderWidth(1, 0, 0, 0).BorderColor(a.p.hairline).Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				dot := a.p.success
				name := "cohere transcribe 2 nano · q8_0"
				right := models.HumanSize(models.TotalSize())
				switch a.EngineStatus {
				case StatusLoading:
					dot, name, right = a.p.warning(), "loading model…", ""
				case StatusDownloading:
					dot, name = a.p.warning(), "downloading models…"
					if a.DLTotal > 0 {
						right = fmt.Sprintf("%.0f%%", 100*float64(a.DLDone)/float64(a.DLTotal))
					}
				case StatusMissing:
					dot, name, right = a.p.faint, "models not downloaded", ""
				case StatusError:
					dot, name, right = a.p.danger, "model error", ""
				}
				ui.Box(c).Size(6, 6).Radius(999).Background(dot)
				ui.Text(c, name).FontSize(10).TextColor(a.p.muted).SingleLine()
				ui.Spacer(c)
				ui.Text(c, right).FontSize(10).TextColor(a.p.faint).FontFeatures("tnum")
			})
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				hint := "14 languages · offline"
				if a.EngineStatus == StatusMissing || a.EngineStatus == StatusError {
					hint = "click Set up to download"
				}
				ui.Text(c, hint).FontSize(10).TextColor(a.p.faint).Cursor(ui.CursorPointer)
			})
		})
	})
}

func (a *App) newSessionButton(c *ui.Context) {
	btn := ui.ButtonBase(c).Height(34).Radius(8).PaddingX(11).Background(a.p.surface).
		Border(1, a.p.border).TextColor(a.p.text).Label("New session").Cursor(ui.CursorPointer)
	if btn.Hovered() {
		btn.Background(a.p.hover)
	}
	btn.Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, iconPlus).Size(12, 12).TextColor(a.p.accent)
			ui.Text(c, "New session").FontSize(11.5).FontWeight(500).TextColor(a.p.text)
			ui.Spacer(c)
			ui.Text(c, "⌘R").FontSize(9.5).TextColor(a.p.faint)
		})
	})
	if btn.Clicked() {
		a.startRecording()
	}
}

func (a *App) sessionRow(c *ui.Context, s *session.Session) {
	selected := s.ID == a.Active
	row := ui.Row(c).Key(s.ID).Height(52).Padding(8, 8).Radius(7).Gap(8).
		AlignItems(ui.Center).Cursor(ui.CursorPointer)
	switch {
	case selected:
		row.Background(a.p.surface)
	case row.Hovered():
		row.Background(a.p.hover)
	}
	row.OnClick(func() { a.selectSession(s.ID) })
	row.ContextMenu(func(m *ui.Menu) {
		if m.Item("Open").Chosen() {
			a.selectSession(s.ID)
		}
		if !a.Recording && m.Item("Refine speakers").Chosen() {
			a.startRefine(s.ID)
		}
		if m.Item("Export Transcript…").Chosen() {
			a.selectSession(s.ID)
			a.ShowExport = true
		}
		m.Separator()
		if m.Item("Delete Session").Chosen() {
			a.deleteSession(s.ID)
		}
	})
	row.Children(func() {
		ui.Box(c).Width(2).Height(28).Radius(999).Background(func() ui.Color {
			if selected {
				return a.p.accent
			}
			return ui.Transparent
		}())

		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, s.Title).FontSize(12).FontWeight(500).TextColor(a.p.text).
				SingleLine().Ellipsis("…")
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				dur := s.Duration
				if a.Recording && s.ID == a.Active {
					dur = a.Elapsed
				}
				ui.Text(c, session.Stamp(dur)).FontSize(9.5).TextColor(a.p.muted)
				ui.Text(c, "·").FontSize(9.5).TextColor(a.p.faint)
				ui.Text(c, a.speakerLabel(s)).FontSize(9.5).TextColor(a.p.muted)
				ui.Spacer(c)
				a.speakerDots(c, s)
			})
		})
	})
}

func (a *App) speakerDots(c *ui.Context, s *session.Session) {
	seen := map[string]bool{}
	n := 0
	for _, seg := range s.Segments {
		if seen[seg.Speaker] {
			continue
		}
		seen[seg.Speaker] = true
		sp := s.Speaker(seg.Speaker)
		ui.Box(c).Size(5, 5).Radius(999).Background(a.speakerColor(sp))
		n++
		if n == 4 {
			return
		}
	}
	if n == 0 {
		ui.Box(c).Size(5, 5).Radius(999).Background(a.p.faint)
	}
}

func (a *App) speakerLabel(s *session.Session) string {
	if a.Recording && s.ID == a.Active && s.SpeakerCount() == 0 {
		return "listening"
	}
	return s.SpeakerSummary()
}

func (a *App) content(c *ui.Context, bar ui.TitleBar) {
	pane := ui.Column(c).Grow(1).MinWidth(0).AlignItems(ui.Stretch)
	pane.Background(a.p.bg)
	pane.Children(func() {
		a.header(c, bar)
		if a.active() != nil {
			a.playerBar(c)
			ui.Box(c).Height(1).Shrink(0).Background(a.p.hairline)
		}
		a.transcript(c)
		a.bottomBar(c)
	})
}

func (a *App) header(c *ui.Context, bar ui.TitleBar) {
	s := a.active()
	ui.Row(c).Height(64).Shrink(0).Padding(0, max32(24, bar.Right+14), 0, 24).
		AlignItems(ui.Center).Gap(16).DragWindow().Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			title := "No session"
			if s != nil {
				title = s.Title
			}
			ui.Text(c, title).FontSize(sizeTitle).FontWeight(600).
				TextColor(a.p.text).SingleLine().Ellipsis("…")
			ui.Row(c).Gap(0).AlignItems(ui.Center).Children(func() {
				if s == nil {
					ui.Text(c, "Press record to start listening").FontSize(sizeMeta).TextColor(a.p.muted)
					return
				}
				first := true
				sep := func() {
					if !first {
						ui.Text(c, "  ·  ").FontSize(sizeMeta).TextColor(a.p.faint)
					}
					first = false
				}
				item := func(text string) {
					sep()
					ui.Text(c, text).FontSize(sizeMeta).TextColor(a.p.muted)
				}
				item(session.Ago(s.Started) + ", " + s.Started.Format("15:04"))
				dur := s.Duration
				if a.Recording && s.ID == a.Active {
					dur = a.Elapsed
				}
				item(session.Stamp(dur))
				sep()
				sp := ui.Text(c, a.speakerLabel(s)).FontSize(sizeMeta).TextColor(a.p.muted).
					Cursor(ui.CursorPointer).Tooltip("Rename speakers")
				if sp.Clicked() {
					a.ShowSpeakers = true
				}
				lang := session.LanguageName(s.Language)
				if s.Language == "" || s.Language == "auto" {
					lang = "Auto language"
				}
				sep()
				lt := ui.Text(c, lang).FontSize(sizeMeta).TextColor(a.p.muted).
					Cursor(ui.CursorPointer).Tooltip("Choose the language for proofreading")
				if lt.Clicked() {
					a.ShowLanguage = true
				}
			})
		})

		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			a.recordButton(c)
			a.refineButton(c)
			a.proofreadButton(c)
			a.iconButton(c, iconExport, "Export", func() { a.ShowExport = true })
			a.iconButton(c, iconGear, "Settings", func() { a.ShowSettings = true })
		})
	})
}

func (a *App) recordButton(c *ui.Context) {
	label := "Record"
	if a.Recording {
		label = "Stop"
	}
	disabled := a.Refining || a.Proofreading || (!a.Recording && (a.EngineStatus != StatusReady || a.Engine == nil))
	btn := ui.ButtonBase(c).Height(32).PaddingX(11).Radius(8).Label(label).
		Border(1, a.p.border).Cursor(ui.CursorPointer)
	switch {
	case a.Recording:
		btn.Background(a.p.accent).Border(0, ui.Transparent).TextColor(a.p.accentOn)
	case disabled:
		// Still clickable when the model is missing: it opens setup.
		if btn.Hovered() {
			btn.Background(a.p.hover)
		}
	case btn.Hovered():
		btn.Background(a.p.hover)
	}
	btn.Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Center).Gap(8).Children(func() {
			switch {
			case a.Refining:
				ui.Spinner(c).Size(12, 12).TextColor(a.p.muted)
				ui.Text(c, "Refining").FontSize(11.5).FontWeight(500).TextColor(a.p.muted)
			case a.Recording:
				ui.Box(c).Size(7, 7).Radius(1.5).Background(a.p.accentOn)
				ui.Text(c, session.Stamp(a.Elapsed)).FontSize(11.5).FontWeight(600).
					TextColor(a.p.accentOn).FontFeatures("tnum")
			case a.EngineStatus == StatusLoading:
				ui.Spinner(c).Size(12, 12).TextColor(a.p.muted)
				ui.Text(c, "Loading model").FontSize(11.5).TextColor(a.p.muted)
			case a.EngineStatus != StatusReady:
				ui.Box(c).Size(7, 7).Radius(999).Border(1, a.p.faint)
				ui.Text(c, "Set up").FontSize(11.5).FontWeight(500).TextColor(a.p.text)
			default:
				ui.Box(c).Size(7, 7).Radius(999).Background(a.p.accent)
				ui.Text(c, "Record").FontSize(11.5).FontWeight(500).TextColor(a.p.text)
				ui.Text(c, "⌘R").FontSize(9.5).TextColor(a.p.faint)
			}
		})
	})
	if btn.Clicked() {
		if a.Recording {
			a.stopRecording()
		} else if a.EngineStatus != StatusReady {
			a.ShowSetup = true
		} else {
			a.startRecording()
		}
	}
}

func (a *App) refineButton(c *ui.Context) {
	s := a.active()
	if s == nil || a.Recording {
		return
	}
	ready := a.EngineStatus == StatusReady && a.Engine != nil
	btn := ui.ButtonBase(c).Size(32, 32).Radius(8).Label("Refine speakers").
		Cursor(ui.CursorPointer).TextColor(a.p.muted)
	switch {
	case a.Refining:
		btn.Tooltip("Refining speakers…")
	case !ready:
		btn.Tooltip("Models are not loaded")
	default:
		btn.Tooltip("Refine speaker labels")
	}
	if a.Refining || a.Proofreading || !ready {
		btn.Disabled(true)
	} else if btn.Hovered() {
		btn.Background(a.p.hover).TextColor(a.p.text)
	}
	btn.Children(func() {
		if a.Refining {
			ui.Spinner(c).Size(13, 13).TextColor(a.p.accent)
		} else {
			ui.Icon(c, iconRefine).Size(14, 14)
		}
	})
	if btn.Clicked() && !a.Refining {
		a.startRefine(s.ID)
	}
}

func (a *App) proofreadButton(c *ui.Context) {
	s := a.active()
	if s == nil {
		return
	}
	corrected := a.proofreadCount(s) > 0
	btn := ui.ButtonBase(c).Size(32, 32).Radius(8).Label("Proofread").
		Cursor(ui.CursorPointer).TextColor(a.p.muted)
	switch {
	case a.Proofreading:
		btn.Tooltip("Proofreading…")
	case corrected:
		btn.TextColor(a.p.accent).Tooltip("Review proofreading changes")
	default:
		btn.Tooltip("Proofread with LFM2.5")
	}
	if a.Recording || a.Refining {
		btn.Disabled(true)
	} else if btn.Hovered() && !a.Proofreading {
		btn.Background(a.p.hover)
	}
	btn.Children(func() {
		if a.Proofreading {
			ui.Spinner(c).Size(13, 13).TextColor(a.p.accent)
		} else {
			ui.Icon(c, iconSpark).Size(14, 14)
		}
	})
	if btn.Clicked() && !a.Proofreading {
		switch {
		case corrected:
			a.ShowProofread = true
		case a.ProofRead == nil || !a.ProofRead.Available():
			a.Notice = "This build has no llama.cpp runtime, so proofreading is unavailable."
		case !a.ProofRead.ModelPresent():
			a.Proofread = true
			a.pdAutoRun = true
			a.savePrefs()
			a.StartProofreadDownload()
			a.Notice = "Downloading LFM2.5…"
		default:
			a.Proofread = true
			a.savePrefs()
			a.startProofread(s.ID)
		}
	}
}

func (a *App) iconButton(c *ui.Context, icon *ui.SVG, label string, fn func()) {
	btn := ui.ButtonBase(c).Size(32, 32).Radius(8).Label(label).Tooltip(label).
		Cursor(ui.CursorPointer).TextColor(a.p.muted)
	if btn.Hovered() {
		btn.Background(a.p.hover).TextColor(a.p.text)
	}
	btn.Children(func() { ui.Icon(c, icon).Size(15, 15) })
	if btn.Clicked() {
		fn()
	}
}

func (a *App) playerBar(c *ui.Context) {
	s := a.active()
	ui.Row(c).Height(58).Shrink(0).Padding(0, 24).Gap(14).AlignItems(ui.Center).Children(func() {
		play := ui.ButtonBase(c).Size(30, 30).Radius(999).Label("Play").
			Background(a.p.surface).Border(1, a.p.border).TextColor(a.p.text).Cursor(ui.CursorPointer).
			Disabled(a.Recording)
		if play.Hovered() {
			play.Background(a.p.hover)
		}
		play.Children(func() {
			if a.Playing {
				ui.Icon(c, iconPause).Size(12, 12)
			} else {
				ui.Icon(c, iconPlay).Size(12, 12)
			}
		})
		if play.Clicked() {
			a.togglePlay()
		}

		now := session.Stamp(a.Position)
		total := session.Stamp(s.Duration)
		if a.Recording {
			now = session.Stamp(a.Elapsed)
			total = "live"
		}
		ui.RichText(c,
			ui.Span{Text: now, Color: a.p.text},
			ui.Span{Text: " / ", Color: a.p.faint},
			ui.Span{Text: total, Color: a.p.muted},
		).FontSize(sizeMeta).FontFeatures("tnum").Width(104)

		a.waveform(c, s)

		if a.Recording {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(6, 6).Radius(999).Background(a.p.accent)
				ui.Text(c, "listening").FontSize(10.5).TextColor(a.p.muted)
			})
		} else {
			ui.Text(c, "1×").FontSize(10.5).TextColor(a.p.faint).Tooltip("Playback speed")
		}
	})
}

func (a *App) waveform(c *ui.Context, s *session.Session) {
	duration := s.Duration
	if duration <= 0 {
		duration = time.Minute
	}
	progress := float32(0)
	if duration > 0 {
		progress = float32(a.Position) / float32(duration)
	}
	live := a.Recording
	box := ui.Box(c).Height(34).Grow(1).MinWidth(80)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if live || a.Playing {
			p.AnimationFrameRate(20)
		}
		levels := a.levelSnapshot()
		n := len(levels)
		if n > 110 {
			levels = levels[n-110:]
			n = len(levels)
		}
		if n == 0 || r.W <= 0 {
			return
		}
		gap := float32(2)
		bw := (r.W - gap*(float32(n)-1)) / float32(n)
		if bw < 1 {
			bw = 1
			gap = 0
		}
		mid := r.Y + r.H/2
		for i, v := range levels {
			if v < 0 {
				v = -v
			}
			h := v * r.H
			if h < 1 {
				h = 1
			}
			x := r.X + float32(i)*(bw+gap)
			played := progress > 0 && float32(i)/float32(n) < progress
			col := a.p.wave
			if played || live {
				col = a.p.wavePlayed
			}
			if live && i < n-1 {
				col = ui.RGBA(
					uint8(float32(a.p.wavePlayed.R)*(1-0.65*float32(n-i)/float32(n))),
					uint8(float32(a.p.wavePlayed.G)*(1-0.65*float32(n-i)/float32(n))),
					uint8(float32(a.p.wavePlayed.B)*(1-0.65*float32(n-i)/float32(n))),
					1,
				)
			}
			p.Fill(ui.Rect{X: x, Y: mid - h/2, W: bw, H: h}, col, bw/2)
		}
		if live {
			// A recording head that breathes, so the meter is alive even
			// between audio blocks.
			pulse := 0.45 + 0.35*float32(math.Sin(float64(p.Now().UnixMilli())/240))
			head := ui.RGBA(a.p.wavePlayed.R, a.p.wavePlayed.G, a.p.wavePlayed.B, pulse)
			p.Fill(ui.Rect{X: r.X + r.W - 2, Y: r.Y, W: 2, H: r.H}, head, 1)
			p.Fill(ui.Rect{X: r.X + r.W - 4, Y: mid - 3, W: 6, H: 6}, a.p.wavePlayed, 3)
		}
	})
}

func (a *App) bottomBar(c *ui.Context) {
	ui.Row(c).Height(30).Shrink(0).Padding(0, 24).AlignItems(ui.Center).
		Gap(9).BorderWidth(1, 0, 0, 0).BorderColor(a.p.hairline).Children(func() {
		switch a.Source {
		case 1:
			ui.Icon(c, iconSystem).Size(12, 12).TextColor(a.p.muted)
			ui.Text(c, "System audio").FontSize(10).TextColor(a.p.muted)
		case 2:
			ui.Icon(c, iconMic).Size(12, 12).TextColor(a.p.muted)
			ui.Text(c, "Microphone").FontSize(10).TextColor(a.p.muted)
		default:
			ui.Icon(c, iconSystem).Size(12, 12).TextColor(a.p.muted)
			ui.Text(c, "System audio").FontSize(10).TextColor(a.p.muted)
			ui.Text(c, "+").FontSize(10).TextColor(a.p.faint)
			ui.Icon(c, iconMic).Size(12, 12).TextColor(a.p.muted)
			ui.Text(c, "Microphone").FontSize(10).TextColor(a.p.muted)
		}
		ui.Spacer(c)
		switch {
		case a.PDDownloading:
			pct := 0
			if a.PDTotal > 0 {
				pct = int(float64(a.PDDone) / float64(a.PDTotal) * 100)
			}
			ui.Spinner(c).Size(10, 10).TextColor(a.p.muted)
			ui.Textf(c, "LFM2.5 %d%%", pct).FontSize(9).
				FontWeight(600).LetterSpacing(0.6).TextColor(a.p.muted)
			a.settingLink(c, "cancel", a.CancelProofreadDownload)
		case a.Proofreading:
			ui.Spinner(c).Size(10, 10).TextColor(a.p.muted)
			ui.Textf(c, "PROOFREADING %d/%d", a.ProofDone, a.ProofTotal).FontSize(9).
				FontWeight(600).LetterSpacing(0.6).TextColor(a.p.muted)
			a.settingLink(c, "cancel", a.CancelProofreading)
		case a.Recording:
			ui.Box(c).Size(5, 5).Radius(999).Background(a.p.accent)
			ui.Text(c, "RECORDING").FontSize(9).FontWeight(600).LetterSpacing(1).
				TextColor(a.p.accent)
		case a.Refining:
			ui.Text(c, "refining speakers…").FontSize(10).TextColor(a.p.muted)
		case a.EngineStatus != StatusReady:
			ui.Text(c, "model "+a.EngineStatus).FontSize(10).TextColor(a.p.faint)
		default:
			ui.Text(c, "cohere transcribe 2 nano").FontSize(10).TextColor(a.p.faint)
			ui.Text(c, "·").FontSize(10).TextColor(a.p.faint)
			ui.Text(c, "ready").FontSize(10).TextColor(a.p.faint)
		}
		if a.Notice != "" {
			ui.Text(c, "·").FontSize(10).TextColor(a.p.faint)
			ui.Text(c, a.Notice).FontSize(10).TextColor(a.p.accent).SingleLine().MaxWidth(360)
		}
	})
}

func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
