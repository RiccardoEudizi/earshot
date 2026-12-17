package views

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"earshot/internal/models"
	"earshot/internal/proofread"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) settingsView(c *ui.Context) {
	ui.Column(c).Fill().AlignItems(ui.Stretch).Background(a.p.bg).Children(func() {
		ui.Row(c).Height(52).Shrink(0).Padding(0, max32(18, c.TitleBar().Right+10), 0, max32(18, c.TitleBar().Left+10)).AlignItems(ui.Center).
			Gap(10).BorderWidth(0, 0, 1, 0).BorderColor(a.p.hairline).DragWindow().Children(func() {
			back := ui.ButtonBase(c).Size(28, 28).Radius(7).Label("Back").TextColor(a.p.muted).
				Cursor(ui.CursorPointer)
			if back.Hovered() {
				back.Background(a.p.hover).TextColor(a.p.text)
			}
			back.Children(func() {
				ui.Text(c, "←").FontSize(14).TextColor(a.p.text)
			})
			if back.Clicked() {
				a.ShowSettings = false
			}
			ui.Text(c, "Settings").FontSize(13).FontWeight(500).TextColor(a.p.text)
			ui.Spacer(c)
			done := ui.ButtonBase(c).Height(28).PaddingX(10).Radius(7).Label("Done").
				Background(a.p.surface).Border(1, a.p.border).TextColor(a.p.text)
			done.Children(func() { ui.Text(c, "Done").FontSize(11) })
			if done.Clicked() {
				a.ShowSettings = false
			}
		})

		ui.Scroll(c).Grow(1).Children(func() {
			ui.Row(c).Justify(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MaxWidth(680).Padding(36, 44, 60, 44).Gap(30).Children(func() {
					a.settingSection(c, "AUDIO", "What Earshot listens to while it records.", func() {
						ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Width(240).Gap(3).Children(func() {
								ui.Text(c, "Sources").FontSize(12.5).TextColor(a.p.text)
								ui.Text(c, "System audio and your microphone are kept as\nseparate channels.").FontSize(10.5).
									FixedLineHeight(16).TextColor(a.p.muted)
							})
							ui.Segmented(c, &a.Source, "Both", "System", "Mic").Label("Audio sources").OnChange(a.savePrefs)
						})
						a.settingDivider(c)
						ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Width(240).Gap(3).Children(func() {
								ui.Text(c, "Input device").FontSize(12.5).TextColor(a.p.text)
								ui.Text(c, "Default system output and microphone").FontSize(10.5).TextColor(a.p.muted)
							})
							ui.Spacer(c)
							ui.Text(c, "Default").FontSize(11).TextColor(a.p.muted)
						})
					})

					a.settingSection(c, "TRANSCRIPTION", "Cohere Transcribe 2 Nano, running on CrispASR on this computer.", func() {
						ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Width(240).Gap(3).Children(func() {
								ui.Text(c, "Speaker diarization").FontSize(12.5).TextColor(a.p.text)
								ui.Text(c, "Refines speaker labels when a recording stops, or on demand.").FontSize(10.5).TextColor(a.p.muted)
							})
							ui.Spacer(c)
							ui.Switch(c, &a.Diarize).Label("Speaker diarization").OnChange(a.savePrefs)
						})
						a.settingDivider(c)
						ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Width(240).Gap(3).Children(func() {
								ui.Text(c, "Expected speakers").FontSize(12.5).TextColor(a.p.text)
								ui.Text(c, "Auto groups voices by similarity; set the count for busy recordings.").FontSize(10.5).TextColor(a.p.muted)
							})
							ui.Spacer(c)
							ui.Select(c, &a.MaxSpeakers, []string{"Auto", "2", "3", "4", "5", "6"}).
								Width(104).Label("Expected speakers")
						})
					})

					a.settingSection(c, "PROOFREADING", "LFM2.5-350M reviews the finished transcript for grammar, punctuation and misheard words.", func() {
						ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Width(240).Gap(3).Children(func() {
								ui.Text(c, "Proofread transcripts").FontSize(12.5).TextColor(a.p.text)
								ui.Text(c, "After the speaker pass. Every change is listed for review.").FontSize(10.5).
									TextColor(a.p.muted)
							})
							ui.Spacer(c)
							ui.Switch(c, &a.Proofread).Label("Proofread transcripts").OnChange(func() {
								a.savePrefs()
								if a.Proofread {
									if a.ProofRead != nil && !a.ProofRead.ModelPresent() {
										a.StartProofreadDownload()
									}
								} else if a.ProofRead != nil {
									a.ProofRead.Stop()
								}
							})
						})
						a.settingDivider(c)
						ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
							dot := a.p.faint
							mark := "—"
							if a.ProofRead != nil && a.ProofRead.ModelPresent() {
								dot, mark = a.p.success, "✓"
							}
							ui.Box(c).Size(6, 6).Radius(999).Background(dot)
							ui.Column(c).Gap(1).Children(func() {
								ui.Text(c, "LFM2.5-350M · Q4_K_M").FontSize(11.5).TextColor(a.p.text)
								ui.Text(c, "grammar and speech-recognition review · LFM Open License v1.0").FontSize(10).TextColor(a.p.muted)
							})
							ui.Spacer(c)
							ui.Text(c, models.HumanSize(proofread.ModelSize())).FontSize(10).
								TextColor(a.p.faint).FontFeatures("tnum")
							ui.Text(c, mark).FontSize(10).TextColor(dot)
						})
						if a.ProofRead != nil && !a.ProofRead.ModelPresent() && !a.PDDownloading {
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								a.primaryAction(c, "Download LFM2.5", a.StartProofreadDownload)
								if !a.ProofRead.Available() {
									ui.Text(c, "llama.cpp runtime missing").FontSize(9.5).TextColor(a.p.danger)
								}
							})
						}
						if a.PDDownloading {
							pct := float32(0)
							if a.PDTotal > 0 {
								pct = float32(a.PDDone) / float32(a.PDTotal)
							}
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Textf(c, "%d%%", int(pct*100)).FontSize(10.5).FontWeight(600).
									TextColor(a.p.text).FontFeatures("tnum")
								ui.Text(c, fmt.Sprintf("%s of %s", models.HumanSize(a.PDDone), models.HumanSize(a.PDTotal))).
									FontSize(10).TextColor(a.p.muted)
								ui.Spacer(c)
								a.settingLink(c, "Cancel", a.CancelProofreadDownload)
							})
							ui.Box(c).Height(5).Radius(2.5).Background(a.p.surface).Draw(func(p *ui.Painter, r ui.Rect) {
								if w := r.W * pct; w > 0 {
									p.Fill(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, a.p.accent, 2.5)
								}
							})
						}
						if a.PDErr != "" {
							ui.Text(c, a.PDErr).FontSize(10).TextColor(a.p.danger).MaxWidth(560)
						}
						if a.ProofRead != nil && a.ProofRead.Ready() && a.active() != nil {
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								a.settingLink(c, "Proofread this session", func() {
									a.ShowSettings = false
									a.startProofread(a.Active)
								})
								if a.proofreadCount(a.active()) > 0 {
									ui.Text(c, "·").FontSize(10.5).TextColor(a.p.faint)
									a.settingLink(c, "Review changes", func() { a.ShowProofread = true })
								}
							})
						}
						ui.Text(c, "Uses the session language. Corrections are in-place only, with a spellcheck fallback for clear one-letter slips; lines that would need rewording are left unchanged. Without a reference transcript this is an edit count, not WER.").
							FontSize(9.5).TextColor(a.p.faint).MaxWidth(600).FixedLineHeight(14)
					})

					a.settingSection(c, "MODELS", "Downloaded on first run and kept in your user data folder.", func() {
						a.modelRow(c, "Cohere Transcribe 2 Nano · Q8_0", "speech · 14 languages · CrispASR", models.HumanSize(models.SpeechSize()), a.hasModels("cohere-transcribe-2-nano/"))
						a.settingDivider(c)
						a.modelRow(c, "Silero VAD", "speech detection", "0.6 MB", a.hasModels("silero"))
						a.settingDivider(c)
						a.modelRow(c, "Pyannote segmentation 3.0", "speaker turns", "6 MB", a.hasModels("pyannote"))
						a.settingDivider(c)
						a.modelRow(c, "3D-Speaker CAM++", "speaker embeddings", "27 MB", a.hasModels("campplus"))
						ready := a.Downloader != nil && a.Downloader.Ready()
						if !ready {
							ui.Row(c).Margin(12, 0, 0, 0).Children(func() {
								a.primaryAction(c, "Download models", a.StartDownload)
							})
						}
						ui.Row(c).Gap(8).Margin(12, 0, 0, 0).AlignItems(ui.Center).Children(func() {
							a.settingLink(c, "Reveal folder", func() {
								if a.ModelsDir != "" {
									_ = mygo.Shell.OpenPath(a.ModelsDir)
								}
							})
							if !ready {
								ui.Text(c, "·").FontSize(10.5).TextColor(a.p.faint)
								a.settingLink(c, "Recheck", func() {
									if a.Downloader != nil && a.Downloader.Ready() {
										a.Notice = "All model files are present."
										a.loadEngine()
									} else {
										a.Notice = "Some model files are missing."
									}
								})
							}
						})
					})

					a.settingSection(c, "APPEARANCE", "One family, one palette, two appearances.", func() {
						ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Width(240).Gap(3).Children(func() {
								ui.Text(c, "Theme").FontSize(12.5).TextColor(a.p.text)
								ui.Text(c, "Earshot follows the desktop by default.").FontSize(10.5).TextColor(a.p.muted)
							})
							ui.Segmented(c, &a.ThemeMode, "System", "Dark", "Light").Label("Theme").OnChange(a.savePrefs)
						})
						a.settingDivider(c)
						ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Width(240).Gap(3).Children(func() {
								ui.Text(c, "Typeface").FontSize(12.5).TextColor(a.p.text)
								ui.Text(c, "Bundled with the app").FontSize(10.5).TextColor(a.p.muted)
							})
							ui.Spacer(c)
							ui.Text(c, "Geist Mono").FontSize(11).TextColor(a.p.muted)
						})
					})

					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(6, 6).Radius(999).Background(a.p.success)
						ui.Text(c, "All processing stays on this computer").FontSize(10).TextColor(a.p.faint)
						ui.Spacer(c)
						ui.Text(c, "Earshot 0.1.0").FontSize(10).TextColor(a.p.faint)
					})
				})
			})
		})
	})
}

func (a *App) settingSection(c *ui.Context, title, about string, body func()) {
	ui.Column(c).Gap(12).Children(func() {
		ui.Column(c).Gap(3).Children(func() {
			labelStyle(c, title)
			ui.Text(c, about).FontSize(11).TextColor(a.p.muted)
		})
		card := ui.Column(c).Padding(14, 16).Gap(12).Radius(10).
			Background(a.p.surface).Border(1, a.p.border)
		card.Children(func() { body() })
	})
}

func (a *App) settingLink(c *ui.Context, label string, fn func()) {
	e := ui.Text(c, label).FontSize(10.5).TextColor(a.p.accent).Cursor(ui.CursorPointer)
	if e.Clicked() {
		fn()
	}
}

func (a *App) settingDivider(c *ui.Context) {
	ui.Box(c).Height(1).Background(a.p.hairline)
}

func (a *App) modelRow(c *ui.Context, name, about, size string, ok bool) {
	dot := a.p.faint
	mark := "↓"
	if ok {
		dot = a.p.success
		mark = "✓"
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(6, 6).Radius(999).Background(dot)
		ui.Column(c).Gap(1).Children(func() {
			ui.Text(c, name).FontSize(11.5).TextColor(a.p.text)
			ui.Text(c, about).FontSize(10).TextColor(a.p.muted)
		})
		ui.Spacer(c)
		ui.Text(c, size).FontSize(10).TextColor(a.p.faint).FontFeatures("tnum")
		ui.Text(c, mark).FontSize(10).TextColor(dot)
	})
}

// hasModels reports whether every file under prefix is present at the right
// size.
func (a *App) hasModels(prefix string) bool {
	if a.Downloader == nil {
		return false
	}
	for _, f := range models.Files {
		if !strings.HasPrefix(f.Name, prefix) {
			continue
		}
		st, err := os.Stat(filepath.Join(a.ModelsDir, f.Name))
		if err != nil || st.Size() != f.Size {
			return false
		}
	}
	return true
}
