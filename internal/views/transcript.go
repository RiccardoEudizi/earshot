package views

import (
	"fmt"

	"earshot/internal/session"

	"github.com/egoist/mygo/ui"
)

func (a *App) transcript(c *ui.Context) {
	s := a.active()
	if s == nil || (len(s.Segments) == 0 && !a.Recording) {
		a.emptyState(c)
		return
	}
	n := len(s.Segments)
	if a.Recording {
		n++
	}
	ui.List(c, &a.transcriptState, n, func(i int) {
		if i >= len(s.Segments) {
			a.liveRow(c)
			return
		}
		a.segmentRow(c, s, i)
	}).Grow(1)
}

func (a *App) segmentRow(c *ui.Context, s *session.Session, i int) {
	seg := s.Segments[i]
	sp := s.Speaker(seg.Speaker)
	row := ui.Row(c).Key(fmt.Sprintf("%s/%d", s.ID, i)).Padding(10, 24, 10, 24).
		Gap(14).AlignItems(ui.Start).BorderWidth(0, 0, 1, 0).BorderColor(a.p.hairline)
	if row.Hovered() {
		row.Background(a.p.hover)
	}
	row.Children(func() {
		ui.Text(c, session.Stamp(seg.Start)).FontSize(sizeSmall).TextColor(a.p.faint).
			FontFeatures("tnum").Width(52).Padding(3, 0, 0, 0)

		ui.Row(c).Width(110).Shrink(0).Gap(8).AlignItems(ui.Center).Padding(2, 0, 0, 0).Children(func() {
			ui.Box(c).Size(7, 7).Radius(999).Background(a.speakerColor(sp))
			ui.Text(c, sp.Name).FontSize(sizeMeta).FontWeight(500).TextColor(a.p.text).
				SingleLine().Ellipsis("…")
		})

		ui.Text(c, seg.Text).Grow(1).MaxWidth(700).FontSize(sizeBody).FixedLineHeight(21).
			TextColor(a.p.text).Selectable()
		if seg.Corrected {
			mark := ui.Text(c, "✎").FontSize(10).TextColor(a.p.accent).
				Cursor(ui.CursorPointer).Tooltip("Proofread — review changes")
			if mark.Clicked() {
				a.ShowProofread = true
			}
		}
	})
}

func (a *App) liveRow(c *ui.Context) {
	ui.Row(c).Padding(10, 24, 14, 24).Gap(14).AlignItems(ui.Start).Children(func() {
		ui.Text(c, session.Stamp(a.Elapsed)).FontSize(sizeSmall).TextColor(a.p.faint).
			FontFeatures("tnum").Width(52).Padding(3, 0, 0, 0)

		label := "Listening"
		hint := "waiting for speech…"
		if a.Transcribing {
			label = "Transcribing"
			hint = "decoding the last few seconds…"
		}
		ui.Row(c).Width(110).Shrink(0).Gap(8).AlignItems(ui.Center).Padding(2, 0, 0, 0).Children(func() {
			ui.Box(c).Size(7, 7).Radius(999).Background(a.p.accent)
			ui.Text(c, label).FontSize(sizeMeta).FontWeight(500).TextColor(a.p.accent)
		})

		ui.Text(c, hint).Grow(1).FontSize(sizeBody).FixedLineHeight(21).
			TextColor(a.p.faint).Italic()
	})
}

func (a *App) emptyState(c *ui.Context) {
	ui.Column(c).Fill().Center().Gap(14).Children(func() {
		ui.Box(c).Size(52, 52).Radius(26).Border(1, a.p.border).Center().Children(func() {
			ui.Box(c).Size(9, 9).Radius(999).Background(a.p.accent)
		})
		ui.Text(c, "Nothing here yet").FontSize(20).FontWeight(600).TextColor(a.p.text)
		ui.Text(c, "Press record and whatever is playing — a call,\na video, a voice note — becomes a transcript.").
			FontSize(sizeBody).FixedLineHeight(21).TextColor(a.p.muted).TextAlign(ui.Center)
		ui.Row(c).Gap(8).Margin(6, 0, 0, 0).Children(func() {
			ui.Text(c, "⌘R").FontSize(10).FontWeight(600).TextColor(a.p.text).
				Padding(4, 7).Radius(5).Background(a.p.surface).Border(1, a.p.border)
			ui.Text(c, "to start").FontSize(10.5).TextColor(a.p.faint)
		})
	})
}
