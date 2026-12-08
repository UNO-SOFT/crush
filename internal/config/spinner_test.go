package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSimpleSpinner(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name   string
		json   string
		simple bool
	}{
		{name: "unset", json: `{}`},
		{name: "empty", json: `{"options":{"tui":{"spinner":""}}}`},
		{name: "scramble", json: `{"options":{"tui":{"spinner":"scramble"}}}`},
		{name: "dots", json: `{"options":{"tui":{"spinner":"dots"}}}`, simple: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg, err := loadFromBytes([][]byte{[]byte(tt.json)})
			require.NoError(t, err)
			cfg.NormalizeOptions()
			require.Equal(t, tt.simple, cfg.SimpleSpinner())
			cfg.NormalizeOptions()
			require.Equal(t, tt.simple, cfg.SimpleSpinner(), "normalization must preserve explicit settings")
		})
	}
}

func TestSimpleSpinnerRejectsInvalidJSON(t *testing.T) {
	t.Parallel()

	_, err := loadFromBytes([][]byte{[]byte(`{"options":{"tui":{"spinner":"rainbow"}}}`)})
	require.ErrorContains(t, err, "spinner expects scramble or dots")
}

func TestSimpleSpinnerNilConfig(t *testing.T) {
	t.Parallel()

	var cfg *Config
	require.False(t, cfg.SimpleSpinner())
	require.False(t, (&Config{}).SimpleSpinner())
}
