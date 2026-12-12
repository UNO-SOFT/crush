package config

import (
	"testing"

	"charm.land/catwalk/v3/pkg/catwalk"
	"github.com/charmbracelet/crush/internal/csync"
	"github.com/stretchr/testify/require"
)

func TestSetModelContextWindowFillsUnknownWindow(t *testing.T) {
	t.Parallel()

	store := NewTestStore(&Config{
		Providers: csync.NewMapFrom(map[string]ProviderConfig{
			"fake": {
				ID: "fake",
				Models: []catwalk.Model{
					{ID: "unknown", Name: "Unknown"},
					{ID: "known", Name: "Known", ContextWindow: 1_000},
				},
				ChatGPTModels: []catwalk.Model{
					{ID: "subscription", Name: "Subscription"},
				},
			},
		}),
	})

	require.True(t, store.SetModelContextWindow("fake", "unknown", 200_000))
	require.EqualValues(t, 200_000, store.Config().GetModel("fake", "unknown").ContextWindow)

	require.True(t, store.SetModelContextWindow("fake", "subscription", 128_000))
	require.EqualValues(t, 128_000, store.Config().GetModel("fake", "subscription").ContextWindow)

	require.False(t, store.SetModelContextWindow("fake", "known", 1))
	require.EqualValues(t, 1_000, store.Config().GetModel("fake", "known").ContextWindow, "a known window is not overwritten")

	require.False(t, store.SetModelContextWindow("fake", "unknown", 300_000), "a learned window is not overwritten")

	require.False(t, store.SetModelContextWindow("missing", "unknown", 200_000))
	require.False(t, store.SetModelContextWindow("fake", "missing", 200_000))
	require.False(t, store.SetModelContextWindow("fake", "missing", 0))
	require.False(t, store.SetModelContextWindow("", "unknown", 200_000))
}
