package chat

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/crush/internal/agent/tools"
	"github.com/charmbracelet/crush/internal/message"
	"github.com/charmbracelet/crush/internal/ui/anim"
	"github.com/charmbracelet/crush/internal/ui/styles"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

// A pending tool call with the dots spinner option draws one slowly
// advancing glyph instead of the scrambled rune field.
func TestWriteToolPendingUsesSimpleSpinner(t *testing.T) {
	t.Parallel()

	sty := styles.CharmtonePantera()
	sty.WorkingSpinnerSimple = true
	tc := message.ToolCall{
		ID:          "write1",
		Name:        tools.WriteToolName,
		Input:       `{"file_path":"main.go"}`,
		StartedAtMs: time.Now().UnixMilli(),
	}
	item := NewWriteToolMessageItem(&sty, tc, nil, false)
	require.True(t, item.(Animatable).Spinning())

	render := ansi.Strip(item.Render(100))
	require.Contains(t, render, "Write")

	var drawn []string
	for _, glyph := range anim.GlyphFrames {
		if strings.Contains(render, glyph) {
			drawn = append(drawn, glyph)
		}
	}
	require.Len(t, drawn, 1, "a simple spinner draws exactly one braille glyph: %q", render)

	// The scramble characters must be gone entirely.
	for _, r := range "£€%^&*()+=_#" {
		require.NotContains(t, render, string(r), "no scrambled runes expected: %q", render)
	}
}

// The default setting keeps the scrambled rune field.
func TestWriteToolPendingDefaultsToScramble(t *testing.T) {
	t.Parallel()

	sty := styles.CharmtonePantera()
	tc := message.ToolCall{
		ID:          "write2",
		Name:        tools.WriteToolName,
		Input:       `{"file_path":"main.go"}`,
		StartedAtMs: time.Now().UnixMilli(),
	}
	item := NewWriteToolMessageItem(&sty, tc, nil, false)

	render := ansi.Strip(item.Render(100))
	require.Contains(t, render, "Write")
	for _, glyph := range anim.GlyphFrames {
		require.NotContains(t, render, glyph, "the default spinner draws no braille glyph: %q", render)
	}
}
