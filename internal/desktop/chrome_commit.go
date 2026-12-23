package desktop

import (
	"context"
	"gitowl/internal/desktop/designicons"
	"strings"

	"github.com/egoist/mygo/ui"

	"gitowl/internal/workflow"
)

// chromeComposer is the Current changes commit box: branch, summary,
// description, Generate Draft, Amend previous commit and one Commit
// button. It stays under the file list at every width.
func (u *UI) chromeComposer(c *ui.Context) {
	if u.repo == nil {
		return
	}
	u.cm.syncFields()
	tk := kitDesignTokens(c.Theme().Dark)
	u.notePartialReminder()
	// The message block folds only while both areas have files, and opens
	// again when one empties, so a folded panel never hides the only area
	// left to review.
	if u.chrome.composerHidden && !u.commitCanCollapse() {
		u.chrome.composerHidden = false
	}
	// The bar and the panel share one slot that slides between their heights
	// over composerSlide. The bar fades out as the panel fades in.
	target := float32(1)
	if u.chrome.composerHidden {
		target = 0
	}
	slot := ui.Column(c).FillWidth().Shrink(0)
	p := slot.Animate("composer", target, composerSlide)
	if p > 0 {
		// At rest the slot is not clipped, so the folded bar's draft
		// bubble can float above it.
		slot.Clip()
	}
	barH := float32(kitToolbarH + 20)
	cardH := max(u.chrome.composerH, barH)
	if p > 0 && p < 1 {
		// Mid-slide the slot is the two heights' blend. At rest it takes
		// its natural height, so a panel not yet measured is never
		// clipped and the folded bar can hold a draft bubble above it.
		slot.Height(barH*(1-p) + cardH*p)
	}
	slot.Children(func() {
		if p < 1 {
			u.chromeComposerBar(c, tk, barH, p)
		}
		if p > 0 {
			u.chromeComposerCard(c, tk, p)
		}
	})
}

// chromeComposerCard draws the commit panel card at opacity p, and keeps its
// height for the slide.
func (u *UI) chromeComposerCard(c *ui.Context, tk kitTokens, p float32) {
	branch := u.snap.Branch
	if u.snap.Detached {
		branch = u.t("detachedHead")
	}
	// The composer is a bordered card, as the design's commit panel is.
	card := ui.Column(c).FillWidth().Shrink(0).Padding(10, 12).Opacity(p)
	card.Children(func() {
		ui.Column(c).FillWidth().Padding(12).Gap(10).Radius(14).
			Background(tk.surf).Border(1, tk.border).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, branch).FontSize(12).FontWeight(600).TextColor(tk.muted).
					SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
				// The chevron folds the panel while both areas have
				// files; the bar below reopens it, keeping the message
				// and the draft.
				if u.commitCanCollapse() {
					fold := kitIconButton(c, designicons.ChevronDown(), u.t("commitPanelCollapse"), tk, false)
					if fold.Clicked() {
						u.chrome.composerHidden = true
						// Folding shows the bubble again, even one
						// dismissed with Esc before.
						u.chrome.bubbleHidden = ""
					}
				}
			})
			u.chromeDraftCard(c, tk)
			u.chromeSummaryRow(c, tk)
			desc := ui.TextArea(c, &u.cm.description).FillWidth().
				Label(u.t("commitBDescription")).Placeholder(u.t("commitBDescriptionHint"))
			u.chromeMarkFocus(desc)
			if desc.Changed() {
				u.cm.recompose()
				u.answerHint()
			}
			desc.OnShortcut(ui.Cmd, ui.KeyEnter, u.commitShortcut)
			u.chromeCommitResult(c, tk)
			ui.Text(c, u.commitStatus()).FontSize(12).TextColor(tk.muted).Wrap()
			u.chromeIdentityLine(c, tk)
			u.chromePartialReminder(c, tk)
			u.chromeCommitActions(c, tk)
		})
	})
	u.chrome.composerH = card.Bounds().H
}

func (u *UI) chromeSummaryRow(c *ui.Context, tk kitTokens) {
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		box := ui.TextInput(c, &u.cm.summary).Grow(1).MinWidth(0).FillWidth().
			Height(kitFieldH).Label(u.t("commitBSummary")).Placeholder(u.t("commitBSummaryHint"))
		u.chromeMarkFocus(box)
		if box.Changed() {
			u.cm.recompose()
			u.answerHint()
		}
		box.OnShortcut(ui.Cmd, ui.KeyEnter, u.commitShortcut)
		n := len([]rune(u.cm.summary))
		count := ui.Text(c, u.t("commitBCount", "n", n)).Font("monospace").
			FontSize(11).SingleLine().Shrink(0)
		if n > summaryLimit {
			count.TextColor(tk.warn)
		} else {
			count.TextColor(tk.muted)
		}
	})
}

func (u *UI) chromeDraftCard(c *ui.Context, tk kitTokens) {
	d := u.ai.pending
	if d == nil || u.ai.generating {
		return
	}
	ui.Column(c).FillWidth().Padding(10).Gap(8).Radius(12).
		Background(tk.surf).Border(1, tk.bd2).Children(func() {
		ui.Text(c, d.Text).FontSize(13).TextColor(tk.muted).Wrap().MaxLines(3).Ellipsis("…")
		ui.Row(c).Gap(8).Wrap().Children(func() {
			if u.suggestStale(d) {
				if kitSecondaryButton(c, u.t("draftUseAnyway"), tk, false).Clicked() {
					u.useDraft(*d)
				}
				if kitSecondaryButton(c, u.t("draftRegenerate"), tk, false).Clicked() {
					u.generateDraft()
				}
				return
			}
			if kitSecondaryButton(c, u.t("draftReplace"), tk, false).Clicked() {
				u.useDraft(*d)
			}
			if kitSecondaryButton(c, u.t("draftDiscard"), tk, false).Clicked() {
				u.ai.pending = nil
			}
		})
	})
}

func (u *UI) chromeCommitResult(c *ui.Context, tk kitTokens) {
	switch {
	case u.cm.hint != nil:
		h := u.cm.hint
		ui.Text(c, u.t("error"+string(h.code))).Wrap().TextColor(tk.del)
		if h.detail != "" {
			ui.Text(c, h.detail).FontSize(12).Wrap().TextColor(tk.muted)
		}
		if h.code == workflow.CodeIdentityMissing && u.prefs.CommitIdentity {
			set := kitSecondaryButton(c, u.t("identitySet"), tk, false)
			u.focusReturn(set, "identityFix")
			u.chromeMarkFocus(set)
			if set.Clicked() {
				u.openIdentity()
			}
		}
	case u.ai.err != nil:
		e := u.ai.err
		ui.Text(c, u.t("error"+string(e.code))).Wrap().TextColor(tk.del)
		if e.detail != "" {
			ui.Text(c, e.detail).FontSize(12).Wrap().TextColor(tk.muted)
		}
	case u.cm.last != nil:
		ui.Text(c, u.t("committedAs", "hash", u.cm.last.Short(), "subject", u.cm.last.Subject)).
			Wrap().TextColor(tk.add)
	}
}

func (u *UI) chromeCommitActions(c *ui.Context, tk kitTokens) {
	staged := len(areaChanges(u.snap, workflow.Staged))
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
		u.chromeGenerateDraft(c, tk)
		ui.Text(c, u.t("aiSuggestUses", "count", staged)).FontSize(12).TextColor(tk.muted).SingleLine()
	})
	u.chromeAmendToggle(c, tk)
	// Commit spans the card's width, as the design's primary action does.
	u.chromeCommitButton(c, tk, true)
}

// commitCanCollapse reports that both staged and unstaged files exist, so
// folding the message block still leaves a list to review: untracked files
// alone do not count.
func (u *UI) commitCanCollapse() bool {
	return len(u.snap.Staged) > 0 && len(u.snap.Unstaged) > 0
}

// chromePartialReminder warns that staged files have new worktree changes,
// with Stage All to fold them in. It shows once per content fingerprint.
func (u *UI) chromePartialReminder(c *ui.Context, tk kitTokens) {
	if u.wt.partialShown == "" {
		return
	}
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		ui.Text(c, u.t("stagedChangedAgain")).FontSize(12).TextColor(tk.warn).Wrap().Grow(1).MinWidth(0)
		u.chromeBulkButton(c, tk, false)
	})
}

// chromeCommitButton draws Commit, dimmed with its reason while commitBlock
// says why it cannot run, and reports a click on it.
func (u *UI) chromeCommitButton(c *ui.Context, tk kitTokens, fill bool) bool {
	block := u.commitBlock()
	off := block != ""
	btn := kitPrimaryButton(c, u.t("commitAction"), tk, false)
	if fill {
		btn.FillWidth()
	}
	if off && block != "busy" {
		btn.Tooltip(u.commitStatus()).Description(u.commitStatus())
	}
	if off {
		btn.Opacity(.45)
	}
	clicked := btn.Clicked()
	if clicked && !off {
		u.commit()
	}
	return clicked
}

// chromeGenerateDraft draws the draft action with its busy and disabled
// states, and reports a click on it.
func (u *UI) chromeGenerateDraft(c *ui.Context, tk kitTokens) bool {
	if u.ai.generating {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			kitSpinner(c, tk, 14)
			ui.Text(c, u.t("draftWriting")).FontSize(12).TextColor(tk.muted).SingleLine()
		})
		return false
	}
	block := u.draftBlock()
	off := block != ""
	b := kitSecondaryButtonIcon(c, designicons.Sparkle(), u.t("draftGenerate"), tk)
	if off && block != "busy" {
		b.Tooltip(u.t(block)).Description(u.t(block))
	}
	if off {
		b.Opacity(.45)
	}
	clicked := b.Clicked()
	if clicked && !off {
		u.generateDraft()
	}
	return clicked
}

func (u *UI) chromeAmendToggle(c *ui.Context, tk kitTokens) {
	disabled := u.snap.Unborn()
	on := u.cm.amend
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		box := kitCheckbox(c, &on, u.t("amendToggle"), tk, disabled)
		if disabled {
			box.Tooltip(u.t("errorAmendUnborn"))
		}
		if box.Clicked() && !disabled {
			u.chromeToggleAmend(!u.cm.amend)
		}
		ui.Text(c, u.t("amendToggle")).FontSize(12).TextColor(tk.muted).SingleLine().PassThrough()
	})
}

// chromeToggleAmend turns amend on or off without loading the previous
// commit's message or swapping drafts.
func (u *UI) chromeToggleAmend(on bool) {
	if on == u.cm.amend {
		return
	}
	u.cm.amend = on
	u.cm.hint = nil
}

func (u *UI) chromeDraftAppliesDirectly() bool {
	msg := strings.TrimSpace(u.cm.message)
	if msg == "" {
		return true
	}
	return u.ai.draftedByAI && msg == strings.TrimSpace(u.ai.applied)
}

// chromeAmend rewrites HEAD with the current message and staged files.
// Unlike the Onevra path, a message-only amend is not a commit: staged
// files are required. workflow.Amend still refuses a pushed commit.
func (u *UI) chromeAmend() {
	if u.snap.Unborn() || strings.TrimSpace(u.cm.message) == "" || len(u.snap.Staged) == 0 {
		return
	}
	u.cm.committing, u.cm.hint = true, nil
	repo, message := u.repo, u.cm.message
	req := workflow.AmendRequest{
		Message:     message,
		Head:        u.snap.Head,
		Staged:      u.snap.StagedFingerprint,
		MessageOnly: false,
	}
	u.background(func() func() {
		snap, c, err := repo.Amend(context.Background(), req)
		return func() {
			if repo != u.repo {
				return
			}
			u.cm.committing = false
			if err != nil {
				n := &notice{code: workflow.CodeOf(err)}
				if e, ok := err.(*workflow.Error); ok {
					n.detail = e.Detail
				}
				u.cm.hint = n
				if snap.Root != "" {
					u.setSnapshot(snap)
				}
				return
			}
			if u.cm.message == message {
				u.cm.amend = false
				u.cm.stash = draft{}
				u.cm.message, u.cm.summary, u.cm.description, u.cm.composed = "", "", "", ""
			}
			u.cm.last = &c
			u.ai.applied, u.ai.pending, u.ai.last, u.ai.draftedByAI = "", nil, nil, false
			u.setSnapshot(snap)
			u.committed()
		}
	})
}

// chromeComposerBar is the commit panel shut to a bar: a chevron that
// reopens it, Generate Draft, and Commit. At progress p it is barH*(1-p)
// tall and fades out, as the panel opens over composerSlide. At rest it takes
// its natural height, so a draft bubble can sit above it.
func (u *UI) chromeComposerBar(c *ui.Context, tk kitTokens, barH, p float32) {
	bar := ui.Column(c).FillWidth().Shrink(0).Opacity(1 - p)
	if p > 0 {
		bar.Height(barH * (1 - p)).Clip()
	}
	bar.Children(func() {
		acted := false
		ui.Column(c).FillWidth().Padding(10, 12).Children(func() {
			ui.Row(c).FillWidth().Height(kitToolbarH).Gap(8).AlignItems(ui.Center).Children(func() {
				show := ui.ButtonBase(c).Size(kitToolbarH, kitToolbarH).Radius(12).
					Background(tk.surf).Border(1, tk.bd2).Label(u.t("commitPanelShow"))
				show.Children(func() {
					ui.Icon(c, designicons.ChevronDown()).Size(16, 16).TextColor(tk.text).Rotate(180)
				})
				if show.Clicked() {
					u.chrome.composerHidden = false
					acted = true
				}
				if u.chromeGenerateDraft(c, tk) {
					acted = true
				}
				ui.Box(c).Grow(1)
				if u.chromeCommitButton(c, tk, false) {
					acted = true
				}
			})
		})
		if p == 0 {
			u.chromeDraftBubble(c, tk, barH, acted)
		}
	})
}

// chromeDraftBubble floats the commit message over the folded bar, above it,
// whether it came from a draft or the user typed it, and offers a pending
// draft's actions. Esc or a press elsewhere only hides it: new input or a new
// draft shows it again. barActed keeps a press on the bar from hiding it, so
// that press still reaches its button.
func (u *UI) chromeDraftBubble(c *ui.Context, tk kitTokens, barH float32, barActed bool) {
	d := u.ai.pending
	summary, desc := strings.TrimSpace(u.cm.summary), strings.TrimSpace(u.cm.description)
	text := summary
	if desc != "" {
		if text != "" {
			text += "\n\n"
		}
		text += desc
	}
	showDraft := d != nil && !u.ai.generating
	draftText := ""
	if d != nil {
		draftText = strings.TrimSpace(d.Text)
	}
	if text == "" && !showDraft {
		u.chrome.bubbleSeen = false
		return
	}
	sig := u.bubbleSig()
	if sig == u.chrome.bubbleHidden {
		u.chrome.bubbleSeen = false
		return
	}
	// The content moved on from what was dismissed: forget the dismissal,
	// so coming back to that content shows the bubble again.
	u.chrome.bubbleHidden = ""
	ui.Column(c).Absolute().Left(12).Right(12).Bottom(barH + 6).Children(func() {
		bubble := ui.Column(c).FillWidth().Padding(10).Gap(8).Radius(12).
			Background(tk.surf).Border(1, tk.bd2).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .25))
		// The press that asked for the draft is outside the bubble, so
		// only a bubble seen in an earlier frame takes an outside press.
		if u.chrome.bubbleSeen && !barActed && (bubble.OverlayShortcut(0, ui.KeyEscape) || bubble.PressedOutside()) {
			u.chrome.bubbleHidden = sig
		}
		bubble.Children(func() {
			// The pending draft and the message are separate parts: the
			// draft keeps its own words and actions while the user types
			// their own message below it.
			if showDraft {
				bubbleLabel(c, tk, u.t("bubbleDraftLabel"))
				ui.Text(c, draftText).FontSize(13).TextColor(tk.text).Wrap().MaxLines(3).Ellipsis("…")
				ui.Row(c).Gap(8).Wrap().Children(func() {
					if u.suggestStale(d) {
						if kitSecondaryButton(c, u.t("draftUseAnyway"), tk, false).Clicked() {
							u.useDraft(*d)
						}
						if kitSecondaryButton(c, u.t("draftRegenerate"), tk, false).Clicked() {
							u.generateDraft()
						}
						return
					}
					if kitSecondaryButton(c, u.t("draftUse"), tk, false).Clicked() {
						u.useDraft(*d)
					}
					if kitSecondaryButton(c, u.t("draftDiscard"), tk, false).Clicked() {
						u.ai.pending = nil
					}
					if kitSecondaryButton(c, u.t("draftRegenerate"), tk, false).Clicked() {
						u.generateDraft()
					}
				})
			}
			if text != "" && (!showDraft || text != draftText) {
				if showDraft {
					ui.Box(c).FillWidth().Height(1).Shrink(0).Background(tk.border)
				}
				bubbleLabel(c, tk, u.t("bubbleMessageLabel"))
				ui.Text(c, text).FontSize(13).TextColor(tk.muted).Wrap().MaxLines(3).Ellipsis("…")
			}
		})
	})
	u.chrome.bubbleSeen = true
}

// bubbleLabel is a small heading that tells the bubble's parts apart.
func bubbleLabel(c *ui.Context, tk kitTokens, label string) {
	ui.Text(c, label).FontSize(11).FontWeight(600).LetterSpacing(.05).TextColor(tk.muted).SingleLine()
}

// bubbleSig identifies what the folded bar's bubble shows: the message and
// the pending draft. A dismissal hides exactly that, so typing or a new
// draft brings the bubble back.
func (u *UI) bubbleSig() string {
	s := u.cm.summary + "\x00" + u.cm.description
	if d := u.ai.pending; d != nil {
		s += "\x00" + d.Text
	}
	return s
}
