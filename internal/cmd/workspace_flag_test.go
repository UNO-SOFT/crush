package cmd

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

// TestBwrapNeedsWorkspace covers the flag pair: bubblewrap confines Crush to
// the directory --workspace names, so on its own it asks for nothing.
func TestBwrapNeedsWorkspace(t *testing.T) {
	t.Parallel()

	cmd := &cobra.Command{}
	cmd.Flags().String("workspace", "", "")
	cmd.Flags().Bool("bwrap", false, "")
	require.NoError(t, cmd.Flags().Parse([]string{"--bwrap"}))

	require.ErrorIs(t, confineToWorkspace(cmd), ErrBwrapNeedsWorkspace)
}
