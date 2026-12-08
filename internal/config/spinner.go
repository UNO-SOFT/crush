package config

import (
	"encoding/json"
	"fmt"
)

// SpinnerStyle selects how the working indicator next to running tools and
// turns animates.
type SpinnerStyle string

const (
	// SpinnerStyleScramble is the colorful field of scrambled characters.
	SpinnerStyleScramble SpinnerStyle = "scramble"
	// SpinnerStyleDots is a single glyph that advances slowly.
	SpinnerStyleDots SpinnerStyle = "dots"
)

// UnmarshalJSON rejects unsupported spinner styles.
func (s *SpinnerStyle) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	style := SpinnerStyle(value)
	switch style {
	case "", SpinnerStyleScramble, SpinnerStyleDots:
		*s = style
		return nil
	default:
		return fmt.Errorf("spinner expects scramble or dots, got %q", value)
	}
}

// SimpleSpinner reports whether the working indicator should draw a single
// slowly advancing glyph instead of the scrambled field.
func (c *Config) SimpleSpinner() bool {
	if c == nil || c.Options == nil || c.Options.TUI == nil {
		return false
	}
	return c.Options.TUI.Spinner == SpinnerStyleDots
}
