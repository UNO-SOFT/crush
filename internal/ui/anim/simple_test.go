package anim

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

// TestSimpleSpinnerWidth verifies that a simple spinner occupies one cell
// plus the label gap, however large Size is.
func TestSimpleSpinnerWidth(t *testing.T) {
	t.Parallel()

	a := New(Settings{ID: "simple", Size: 15, Simple: true})

	require.Equal(t, 1, a.cyclingCharWidth, "a simple spinner draws a single glyph")
	require.Equal(t, 1, a.width, "no label means no gap")
	require.Len(t, a.cyclingFrames, len(GlyphFrames)*simpleSpinnerHold)
	require.True(t, a.initialized.Load(), "a simple spinner has no birth animation")

	b := New(Settings{ID: "simple-label", Size: 15, Label: "Running", Simple: true})
	require.Equal(t, 1+labelGapWidth+len("Running"), b.width)
}

// TestSimpleSpinnerHoldsEachGlyph verifies that the glyph only changes once
// every simpleSpinnerHold frames, which is what makes it slower than the
// per-frame scramble.
func TestSimpleSpinnerHoldsEachGlyph(t *testing.T) {
	t.Parallel()

	a := New(Settings{ID: "simple-hold", Simple: true})
	first := ansi.Strip(a.Render())

	for range simpleSpinnerHold - 1 {
		a.Advance()
		require.Equal(t, first, ansi.Strip(a.Render()),
			"the glyph must be held for %d frames", simpleSpinnerHold)
	}

	a.Advance()
	require.NotEqual(t, first, ansi.Strip(a.Render()), "the glyph must advance after the hold")

	seen := map[string]bool{first: true}
	for range len(GlyphFrames) * simpleSpinnerHold {
		a.Advance()
		seen[ansi.Strip(a.Render())] = true
	}
	for _, glyph := range GlyphFrames {
		require.True(t, seen[glyph], "glyph %q must appear in the cycle", glyph)
	}
}

// TestSimpleSpinnerKeepsOneColor verifies that a simple spinner holds one
// style for every glyph instead of cycling the gradient across columns.
func TestSimpleSpinnerKeepsOneColor(t *testing.T) {
	t.Parallel()

	a := New(Settings{ID: "simple-color", Simple: true, CycleColors: true})
	require.Len(t, a.cyclingFrames, len(GlyphFrames)*simpleSpinnerHold)

	// Every frame is the same SGR sequence around a different glyph, so
	// dropping the glyph leaves the style.
	style := withoutGlyph(a.cyclingFrames[0][0], GlyphFrames[0])
	for i, frame := range a.cyclingFrames {
		require.Equal(t, style, withoutGlyph(frame[0], GlyphFrames[i/simpleSpinnerHold]),
			"frame %d must share the glyph style", i)
	}
}

// withoutGlyph returns s with glyph removed, leaving the escape sequences
// that style it.
func withoutGlyph(s, glyph string) string {
	before, after, _ := strings.Cut(s, glyph)
	return before + after
}

// TestSimpleSpinnerSurvivesThemeSwap verifies that SetColors rebuilds a
// simple spinner without turning it back into a scramble.
func TestSimpleSpinnerSurvivesThemeSwap(t *testing.T) {
	t.Parallel()

	a := New(Settings{ID: "simple-swap", Simple: true, CycleColors: true})
	a.SetColors(nil, nil, nil, nil)

	require.Equal(t, 1, a.cyclingCharWidth)
	require.Len(t, a.cyclingFrames, len(GlyphFrames)*simpleSpinnerHold)
}

// TestSimpleSpinnerIsCachedApart verifies that the frame cache keys off the
// simple flag, so both styles can be live in one process.
func TestSimpleSpinnerIsCachedApart(t *testing.T) {
	t.Parallel()

	base := Settings{ID: "shared", Size: 15}
	simple := base
	simple.Simple = true

	require.NotEqual(t, settingsHash(base), settingsHash(simple))
}
