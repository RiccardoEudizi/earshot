package views

import (
	"fmt"

	"earshot/internal/export"
	"earshot/internal/proofread"
	"earshot/internal/session"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) exportDialog(c *ui.Context) {
	if !a.ShowExport {
		return
	}
	s := a.active()
	if s == nil {
		a.ShowExport = false
		return
	}
	ui.DialogBase(c, &a.ShowExport, func(backdrop, panel ui.Element) {
		a.dialogPanel(backdrop, panel, 408, 16)
		panel.Children(func() {
			ui.Row(c).Children(func() {
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, "Export transcript").FontSize(14).FontWeight(600).TextColor(a.p.text)
					ui.Text(c, s.Title).FontSize(10.5).TextColor(a.p.muted).SingleLine().
						Ellipsis("…").MaxWidth(300)
				})
				ui.Spacer(c)
				a.dialogCloseButton(c, &a.ShowExport)
			})

			labelStyle(c, "FORMAT")
			ui.RadioGroup(c, func() {
				for _, f := range export.Formats {
					ui.Radio(c, &a.ExportFormat, int(f), f.Name()).FontSize(12)
				}
			})

			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				copy := ui.ButtonBase(c).Height(30).PaddingX(10).Radius(7).Label("Copy transcript").
					TextColor(a.p.muted).Cursor(ui.CursorPointer)
				if copy.Hovered() {
					copy.Background(a.p.hover)
				}
				copy.Children(func() { ui.Text(c, "Copy").FontSize(11).TextColor(a.p.text) })
				if copy.Clicked() {
					mygo.Clipboard.WriteText(string(export.Render(s, export.Text)))
					a.Notice = "Transcript copied"
				}
				ui.Spacer(c)
				cancel := ui.ButtonBase(c).Height(30).PaddingX(11).Radius(7).Label("Cancel").
					TextColor(a.p.muted).Cursor(ui.CursorPointer)
				if cancel.Hovered() {
					cancel.Background(a.p.hover)
				}
				cancel.Children(func() { ui.Text(c, "Cancel").FontSize(11).TextColor(a.p.text) })
				if cancel.Clicked() {
					a.ShowExport = false
				}
				btn := ui.ButtonBase(c).Height(30).PaddingX(12).Radius(7).Label("Export").
					Background(a.p.accent).TextColor(a.p.accentOn).Cursor(ui.CursorPointer)
				btn.Children(func() {
					ui.Text(c, "Export…").FontSize(11).FontWeight(600).TextColor(a.p.accentOn)
				})
				if btn.Clicked() {
					a.ShowExport = false
					a.SaveExport()
				}
			})
		})
	})
}

func (a *App) speakersDialog(c *ui.Context) {
	if !a.ShowSpeakers {
		return
	}
	s := a.active()
	if s == nil {
		a.ShowSpeakers = false
		return
	}
	ui.DialogBase(c, &a.ShowSpeakers, func(backdrop, panel ui.Element) {
		a.dialogPanel(backdrop, panel, 432, 14)
		panel.Children(func() {
			ui.Row(c).Children(func() {
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, "Speakers").FontSize(14).FontWeight(600).TextColor(a.p.text)
					ui.Text(c, "Names are saved with this session.").FontSize(10.5).TextColor(a.p.muted)
				})
				ui.Spacer(c)
				a.dialogCloseButton(c, &a.ShowSpeakers)
			})
			for i := range s.Speakers {
				sp := &s.Speakers[i]
				if sp.ID == "" {
					continue
				}
				local := sp.Name
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(7, 7).Radius(999).Background(a.speakerColor(*sp))
					input := ui.TextInput(c, &local).Height(28).FontSize(11.5).Grow(1)
					input.OnChange(func() {
						if local != "" {
							sp.Name = local
							a.saveSession(s)
						}
					})
					if sp.ID == "you" {
						ui.Text(c, "you").FontSize(9.5).TextColor(a.p.faint)
					}
				})
			}
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				if a.EngineStatus == StatusReady && a.Engine != nil && !a.Recording && !a.Refining {
					a.settingLink(c, "Refine speaker labels", func() { a.startRefine(s.ID) })
				} else if a.Refining {
					ui.Spinner(c).Size(10, 10).TextColor(a.p.muted)
					ui.Text(c, "Refining speaker labels…").FontSize(10.5).TextColor(a.p.muted)
				}
				ui.Spacer(c)
				done := ui.ButtonBase(c).Height(30).PaddingX(12).Radius(7).Label("Done").
					Background(a.p.accent).TextColor(a.p.accentOn)
				done.Children(func() { ui.Text(c, "Done").FontSize(11).FontWeight(600).TextColor(a.p.accentOn) })
				if done.Clicked() {
					a.ShowSpeakers = false
				}
			})
		})
	})
}

func (a *App) languageDialog(c *ui.Context) {
	if !a.ShowLanguage {
		return
	}
	s := a.active()
	if s == nil {
		a.ShowLanguage = false
		return
	}
	ui.DialogBase(c, &a.ShowLanguage, func(backdrop, panel ui.Element) {
		a.dialogPanel(backdrop, panel, 420, 12)
		panel.Children(func() {
			ui.Row(c).Children(func() {
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, "Language").FontSize(14).FontWeight(600).TextColor(a.p.text)
					ui.Text(c, "Cohere detects it per utterance; this is the language the proofreader keeps.").
						FontSize(10.5).TextColor(a.p.muted).MaxWidth(340)
				})
				ui.Spacer(c)
				a.dialogCloseButton(c, &a.ShowLanguage)
			})
			ui.Scroll(c).Height(360).Children(func() {
				ui.RadioGroup(c, func() {
					for _, l := range session.Languages {
						ui.Radio(c, &s.Language, l.Code, l.Name).FontSize(12).
							OnChange(func() {
								a.Language = s.Language
								a.savePrefs()
								a.saveSession(s)
							})
					}
				})
			})
			ui.Row(c).Justify(ui.End).Children(func() {
				done := ui.ButtonBase(c).Height(30).PaddingX(12).Radius(7).Label("Done").
					Background(a.p.accent).TextColor(a.p.accentOn)
				done.Children(func() {
					ui.Text(c, "Done").FontSize(11).FontWeight(600).TextColor(a.p.accentOn)
				})
				if done.Clicked() {
					a.ShowLanguage = false
				}
			})
		})
	})
}

func (a *App) proofreadDialog(c *ui.Context) {
	if !a.ShowProofread {
		return
	}
	s := a.active()
	if s == nil {
		a.ShowProofread = false
		return
	}
	var rows []int
	edits, words := 0, 0
	for i, seg := range s.Segments {
		if !seg.Corrected || seg.Original == "" {
			continue
		}
		d := proofread.ComputeDiff(seg.Original, seg.Text)
		edits += d.Edits
		words += len(d.Original)
		rows = append(rows, i)
	}
	rate := 0.0
	if words > 0 {
		rate = float64(edits) / float64(words) * 100
	}
	ui.DialogBase(c, &a.ShowProofread, func(backdrop, panel ui.Element) {
		a.dialogPanel(backdrop, panel, 780, 14)
		panel.Children(func() {
			ui.Row(c).Children(func() {
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, "Proofreading changes").FontSize(14).FontWeight(600).TextColor(a.p.text)
					sub := "LFM2.5-350M"
					if s.Language != "" && s.Language != "auto" {
						sub += " · " + session.LanguageName(s.Language)
					}
					if len(rows) > 0 {
						sub += fmt.Sprintf(" · %d rows · %d word edits (%.1f%%)", len(rows), edits, rate)
					}
					ui.Text(c, sub).FontSize(10.5).TextColor(a.p.muted)
				})
				ui.Spacer(c)
				a.dialogCloseButton(c, &a.ShowProofread)
			})

			if len(rows) == 0 {
				ui.Column(c).Padding(20, 0).Gap(10).Center().Children(func() {
					ui.Text(c, "No corrections").FontSize(12.5).TextColor(a.p.text)
					ui.Text(c, "LFM2.5 left every row as it was recognized.").FontSize(10.5).TextColor(a.p.muted)
					if a.ProofRead != nil && a.ProofRead.Ready() && !a.Recording && !a.Refining {
						a.primaryAction(c, "Proofread this session", func() {
							a.ShowProofread = false
							a.startProofread(s.ID)
						})
					}
				})
			} else {
				ui.List(c, &a.proofList, len(rows), func(i int) {
					idx := rows[i]
					if idx >= len(s.Segments) {
						return
					}
					seg := s.Segments[idx]
					d := proofread.ComputeDiff(seg.Original, seg.Text)
					ui.Column(c).Key(idx).Padding(10, 0, 12, 0).Gap(5).
						BorderWidth(0, 0, 1, 0).BorderColor(a.p.hairline).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, session.Stamp(seg.Start)).FontSize(9.5).TextColor(a.p.faint).
								FontFeatures("tnum")
							ui.Box(c).Size(5, 5).Radius(999).Background(a.speakerColor(s.Speaker(seg.Speaker)))
							ui.Text(c, s.Speaker(seg.Speaker).Name).FontSize(10.5).TextColor(a.p.text)
							ui.Spacer(c)
							if d.Edits > 0 {
								ui.Textf(c, "%d edits", d.Edits).FontSize(9).TextColor(a.p.faint)
							}
							a.settingLink(c, "Revert", func() {
								a.revertOneProofreading(s, idx)
							})
						})
						labelStyle(c, "BEFORE")
						ui.RichText(c, diffSpans(d.Ops, true, a.p)...).FontSize(11).FixedLineHeight(17)
						labelStyle(c, "AFTER")
						ui.RichText(c, diffSpans(d.Ops, false, a.p)...).FontSize(11).FixedLineHeight(17)
					})
				}).Height(400)
			}

			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, "No reference transcript exists, so this is a word-edit count, not WER. LFM2.5-350M is a small model: review the changes and revert anything it got wrong.").
					FontSize(9.5).TextColor(a.p.faint).MaxWidth(700).FixedLineHeight(14)
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					if a.ProofRead != nil && a.ProofRead.Ready() && !a.Proofreading {
						a.settingLink(c, "Proofread again", func() {
							a.ShowProofread = false
							a.startProofread(s.ID)
						})
					}
					ui.Spacer(c)
					if len(rows) > 0 {
						a.settingLink(c, "Revert all", func() {
							a.revertAllProofreading(s)
						})
					}
					done := ui.ButtonBase(c).Height(30).PaddingX(12).Radius(7).Label("Done").
						Background(a.p.accent).TextColor(a.p.accentOn)
					done.Children(func() {
						ui.Text(c, "Done").FontSize(11).FontWeight(600).TextColor(a.p.accentOn)
					})
					if done.Clicked() {
						a.ShowProofread = false
					}
				})
			})
		})
	})
}

// diffSpans paints deleted words in red on the original line and inserted
// words in green on the corrected one.
func diffSpans(ops []proofread.Op, original bool, p palette) []ui.Span {
	var spans []ui.Span
	for _, op := range ops {
		text := op.Text + " "
		switch op.Kind {
		case proofread.Equal:
			c := p.text
			if original {
				c = p.muted
			}
			spans = append(spans, ui.Span{Text: text, Color: c})
		case proofread.Delete:
			if original {
				spans = append(spans, ui.Span{Text: text, Color: p.danger, Strikethrough: true})
			}
		case proofread.Insert:
			if !original {
				spans = append(spans, ui.Span{Text: text, Color: p.success})
			}
		}
	}
	if len(spans) == 0 {
		spans = append(spans, ui.Span{Text: "", Color: p.muted})
	}
	return spans
}

func (a *App) dialogPanel(backdrop, panel ui.Element, width, gap float32) {
	backdrop.Background(ui.RGBA(0, 0, 0, 0.55))
	panel.Width(width).Padding(20).Gap(gap).Radius(12).
		Background(a.p.surface).Border(1, a.p.border).
		Shadow(0, 18, 48, 0, ui.RGBA(0, 0, 0, 0.45))
}

func (a *App) dialogCloseButton(c *ui.Context, open *bool) {
	close := ui.ButtonBase(c).Size(24, 24).Radius(6).Label("Close").
		TextColor(a.p.muted).Cursor(ui.CursorPointer)
	if close.Hovered() {
		close.Background(a.p.hover)
	}
	close.Children(func() { ui.Text(c, "✕").FontSize(11).TextColor(a.p.muted) })
	if close.Clicked() {
		*open = false
	}
}
