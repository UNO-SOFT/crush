package agent

import (
	"context"
	"errors"
	"testing"

	"charm.land/fantasy"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/hooks"
	"github.com/charmbracelet/crush/internal/message"
	"github.com/stretchr/testify/require"
)

// overflowStreamModel rejects tool-bearing requests as too large until
// limit of them have failed, then answers normally. A summary request
// offers no tools, so it always gets through.
type overflowStreamModel struct {
	finishStreamModel
	limit  int
	failed int
}

func (m *overflowStreamModel) Stream(ctx context.Context, call fantasy.Call) (fantasy.StreamResponse, error) {
	if len(call.Tools) > 0 && m.failed < m.limit {
		m.failed++
		return nil, &fantasy.ProviderError{
			Title:              "prompt is too long",
			Message:            "prompt is too long: 250000 tokens > 200000 maximum",
			ContextTooLargeErr: true,
			ContextUsedTokens:  250_000,
			ContextMaxTokens:   200_000,
		}
	}
	return m.finishStreamModel.Stream(ctx, call)
}

func testOverflowAgent(t *testing.T, model *overflowStreamModel) (SessionAgent, fakeEnv) {
	t.Helper()
	env := testEnv(t)
	probe := fantasy.NewAgentTool("probe", "Return a test result.", func(_ context.Context, _ struct{}, _ fantasy.ToolCall) (fantasy.ToolResponse, error) {
		return fantasy.NewTextResponse("ok"), nil
	})
	return testSessionAgent(env, model, &finishStreamModel{text: "title"}, "system", probe), env
}

func TestContextOverflowCompactsAndRetries(t *testing.T) {
	t.Parallel()

	large := &overflowStreamModel{finishStreamModel: finishStreamModel{text: "recovered"}, limit: 1}
	agent, env := testOverflowAgent(t, large)

	sess, err := env.sessions.Create(t.Context(), "session")
	require.NoError(t, err)
	result, err := agent.Run(t.Context(), SessionAgentCall{SessionID: sess.ID, Prompt: "Inspect the workspace."})
	require.NoError(t, err)
	require.NotNil(t, result)

	msgs, err := env.messages.List(t.Context(), sess.ID)
	require.NoError(t, err)
	var prompts, answers []string
	var summaries int
	for _, msg := range msgs {
		switch {
		case msg.IsSummaryMessage:
			summaries++
		case msg.Role == message.User:
			prompts = append(prompts, msg.Content().Text)
		case msg.Role == message.Assistant && msg.Content().Text != "":
			answers = append(answers, msg.Content().Text)
		}
	}
	noteCall := SessionAgentCall{Prompt: "Inspect the workspace.", resumed: true}
	require.Equal(t, 1, summaries, "the overflow must compact once")
	require.Equal(t, 1, large.failed)
	require.Equal(t, []string{"Inspect the workspace.", noteCall.modelPrompt()}, prompts)
	require.Contains(t, answers, "recovered")
}

func TestContextOverflowRetriesOnlyOnce(t *testing.T) {
	t.Parallel()

	large := &overflowStreamModel{finishStreamModel: finishStreamModel{text: "recovered"}, limit: 5}
	agent, env := testOverflowAgent(t, large)

	sess, err := env.sessions.Create(t.Context(), "session")
	require.NoError(t, err)
	_, err = agent.Run(t.Context(), SessionAgentCall{SessionID: sess.ID, Prompt: "Inspect the workspace."})
	require.Error(t, err)
	var providerErr *fantasy.ProviderError
	require.True(t, errors.As(err, &providerErr))
	require.True(t, providerErr.IsContextTooLarge())

	msgs, err := env.messages.List(t.Context(), sess.ID)
	require.NoError(t, err)
	var summaries int
	for _, msg := range msgs {
		if msg.IsSummaryMessage {
			summaries++
		}
	}
	require.Equal(t, 1, summaries, "a second overflow must not compact again")
	require.Equal(t, 2, large.failed, "the request runs exactly once more after compaction")
}

func TestContextOverflowWithoutAutoSummarizeReportsError(t *testing.T) {
	t.Parallel()

	large := &overflowStreamModel{finishStreamModel: finishStreamModel{text: "recovered"}, limit: 1}
	agent, env := testOverflowAgent(t, large)
	agent.(*sessionAgent).disableAutoSummarize = true

	sess, err := env.sessions.Create(t.Context(), "session")
	require.NoError(t, err)
	_, err = agent.Run(t.Context(), SessionAgentCall{SessionID: sess.ID, Prompt: "Inspect the workspace."})
	var providerErr *fantasy.ProviderError
	require.True(t, errors.As(err, &providerErr))
	require.True(t, providerErr.IsContextTooLarge())

	msgs, listErr := env.messages.List(t.Context(), sess.ID)
	require.NoError(t, listErr)
	for _, msg := range msgs {
		require.False(t, msg.IsSummaryMessage, "auto-summarize is off, so nothing may compact")
	}
	require.Equal(t, 1, large.failed)
}

func TestContextOverflowBlockedCompactionReportsError(t *testing.T) {
	t.Parallel()

	large := &overflowStreamModel{finishStreamModel: finishStreamModel{text: "recovered"}, limit: 5}
	agent, env := testOverflowAgent(t, large)
	sa := agent.(*sessionAgent)
	dir := t.TempDir()
	sa.hooks = hooks.NewRunner(hooks.Static(map[string][]config.HookConfig{
		hooks.EventPreCompact: {{Command: `echo "not now" >&2; exit 2`}},
	}), dir, dir)

	sess, err := env.sessions.Create(t.Context(), "session")
	require.NoError(t, err)
	_, err = sa.Run(t.Context(), SessionAgentCall{SessionID: sess.ID, Prompt: "Inspect the workspace."})
	var providerErr *fantasy.ProviderError
	require.True(t, errors.As(err, &providerErr))
	require.True(t, providerErr.IsContextTooLarge(), "the overflow that stopped the turn is what surfaces")
	require.False(t, sa.HasActiveTurn(sess.ID))

	msgs, listErr := env.messages.List(t.Context(), sess.ID)
	require.NoError(t, listErr)
	for _, msg := range msgs {
		require.False(t, msg.IsSummaryMessage, "a blocked PreCompact hook must not leave a summary")
	}
	require.Equal(t, 1, large.failed, "a blocked compaction must not retry the request")
}
