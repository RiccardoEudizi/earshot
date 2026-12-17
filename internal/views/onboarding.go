package views

import (
	"fmt"

	"earshot/internal/models"

	"github.com/egoist/mygo/ui"
)

func (a *App) onboarding(c *ui.Context) {
	ui.Column(c).Fill().AlignItems(ui.Stretch).Background(a.p.bg).Children(func() {
		// A quiet top bar with the wordmark, so the page still feels like
		// the app.
		bar := c.TitleBar()
		ui.Row(c).Height(max32(bar.Height, 52)).Shrink(0).
			Padding(0, 18, 0, max32(18, bar.Left+10)).AlignItems(ui.Center).
			DragWindow().Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(8, 8).Radius(999).Background(a.p.accent)
				ui.Text(c, "EARSHOT").FontSize(10.5).FontWeight(600).LetterSpacing(2.1).
					TextColor(a.p.text)
			})
			ui.Spacer(c)
			if len(a.Sessions) > 0 {
				back := ui.ButtonBase(c).Height(26).PaddingX(9).Radius(6).Label("Back to sessions").
					TextColor(a.p.muted).Cursor(ui.CursorPointer)
				if back.Hovered() {
					back.Background(a.p.hover)
				}
				back.Children(func() { ui.Text(c, "← Sessions").FontSize(10.5).TextColor(a.p.muted) })
				if back.Clicked() {
					a.ShowSetup = false
				}
			}
		})

		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Fill().Center().Padding(40, 24, 60, 24).Children(func() {
				ui.Column(c).Width(560).Gap(22).Children(func() {
					labelStyle(c, "ON-DEVICE TRANSCRIPTION")
					ui.Text(c, "Everything you hear,\nwritten down.").FontSize(30).
						FontWeight(600).LineHeight(1.18).TextColor(a.p.text).Balance()
					ui.Text(c, "Earshot listens to what this computer plays — a call, a video, "+
						"a voice note — and turns it into a transcript with speaker labels. "+
						"Nothing is uploaded.").FontSize(sizeBody).FixedLineHeight(21).
						TextColor(a.p.muted).MaxWidth(500)

					a.modelCard(c)
					a.modelAction(c)

					ui.Row(c).Gap(8).AlignItems(ui.Center).Margin(4, 0, 0, 0).Children(func() {
						ui.Text(c, "14 languages").FontSize(10).TextColor(a.p.faint)
						ui.Text(c, "·").FontSize(10).TextColor(a.p.faint)
						ui.Text(c, "works offline").FontSize(10).TextColor(a.p.faint)
						ui.Text(c, "·").FontSize(10).TextColor(a.p.faint)
						ui.Text(c, "audio stays on this machine").FontSize(10).TextColor(a.p.faint)
					})
				})
			})
		})
	})
}

func (a *App) modelCard(c *ui.Context) {
	card := ui.Column(c).Padding(16, 18).Gap(12).Radius(10).
		Background(a.p.surface).Border(1, a.p.border)
	card.Children(func() {
		ui.Row(c).Children(func() {
			labelStyle(c, "DOWNLOADED ONCE")
			ui.Spacer(c)
			ui.Text(c, models.HumanSize(models.TotalSize())).FontSize(10).
				TextColor(a.p.faint).FontFeatures("tnum")
		})
		a.onboardRow(c, "Cohere Transcribe 2 Nano", "speech recognition · Q8_0 · CrispASR", models.HumanSize(models.SpeechSize()))
		a.settingDivider(c)
		a.onboardRow(c, "Silero VAD", "speech detection", "0.6 MB")
		a.settingDivider(c)
		a.onboardRow(c, "Pyannote 3.0", "speaker turns", "6 MB")
		a.settingDivider(c)
		a.onboardRow(c, "3D-Speaker CAM++", "speaker embeddings", "27 MB")
	})
}

func (a *App) onboardRow(c *ui.Context, name, about, size string) {
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(5, 5).Radius(999).Background(a.p.faint)
		ui.Column(c).Gap(1).Children(func() {
			ui.Text(c, name).FontSize(11.5).TextColor(a.p.text)
			ui.Text(c, about).FontSize(10).TextColor(a.p.muted)
		})
		ui.Spacer(c)
		ui.Text(c, size).FontSize(10).TextColor(a.p.faint).FontFeatures("tnum")
	})
}

func (a *App) modelAction(c *ui.Context) {
	switch a.EngineStatus {
	case StatusMissing:
		a.primaryAction(c, "Download models", a.StartDownload)
	case StatusDownloading:
		a.progressCard(c)
	case StatusLoading:
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c).Size(14, 14).TextColor(a.p.accent)
			ui.Text(c, "Loading Cohere Transcribe…").FontSize(11.5).TextColor(a.p.muted)
		})
	case StatusError:
		errText := a.EngineErr
		ui.Column(c).Gap(8).Children(func() {
			ui.Text(c, "Something went wrong").FontSize(11.5).FontWeight(500).TextColor(a.p.danger)
			ui.Text(c, errText).FontSize(10.5).TextColor(a.p.muted).MaxWidth(500)
			a.primaryAction(c, "Try again", a.StartDownload)
		})
	}
}

func (a *App) primaryAction(c *ui.Context, label string, fn func()) {
	btn := ui.ButtonBase(c).Height(38).PaddingX(16).Radius(8).Label(label).
		Background(a.p.accent).TextColor(a.p.accentOn).Cursor(ui.CursorPointer)
	if btn.Hovered() {
		btn.Background(c.Theme().AccentHover)
	}
	btn.Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(a.p.accentOn)
			ui.Text(c, "→").FontSize(12).TextColor(a.p.accentOn)
		})
	})
	if btn.Clicked() {
		fn()
	}
}

func (a *App) progressCard(c *ui.Context) {
	pct := float32(0)
	if a.DLTotal > 0 {
		pct = float32(a.DLDone) / float32(a.DLTotal)
	}
	ui.Column(c).Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("%.0f%%", pct*100)).FontSize(11.5).FontWeight(600).
				TextColor(a.p.text).FontFeatures("tnum")
			ui.Text(c, fmt.Sprintf("%s of %s", models.HumanSize(a.DLDone), models.HumanSize(a.DLTotal))).
				FontSize(10.5).TextColor(a.p.muted)
			ui.Spacer(c)
			ui.Text(c, a.DLFile).FontSize(9.5).TextColor(a.p.faint).SingleLine().MaxWidth(240)
		})
		track := ui.Box(c).Height(6).Radius(3).Background(a.p.surface)
		track.Draw(func(p *ui.Painter, r ui.Rect) {
			w := r.W * pct
			if w > 0 {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, a.p.accent, 3)
			}
		})
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Keep this window open. Large files can take a few minutes.").
				FontSize(10).TextColor(a.p.faint)
			ui.Spacer(c)
			cancel := ui.ButtonBase(c).Height(26).PaddingX(8).Radius(6).Label("Cancel").
				TextColor(a.p.muted)
			cancel.Children(func() { ui.Text(c, "Cancel").FontSize(10.5) })
			if cancel.Clicked() {
				a.CancelDownload()
			}
		})
	})
}
