package agent

import (
	"context"
	"errors"
	"testing"

	"charm.land/catwalk/v3/pkg/catwalk"
	"charm.land/fantasy"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/charmbracelet/crush/internal/csync"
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
	// inputTokens is reported on successful tool-bearing turns; 0 reports
	// no usage.
	inputTokens int64
}

func (m *overflowStreamModel) Stream(ctx context.Context, call fantasy.Call) (fantasy.StreamResponse, error) {
	if len(call.Tools) == 0 {
		return m.finishStreamModel.Stream(ctx, call)
	}
	if m.failed < m.limit {
		m.failed++
		return nil, &fantasy.ProviderError{
			Title:              "prompt is too long",
			Message:            "prompt is too long: 250000 tokens > 200000 maximum",
			ContextTooLargeErr: true,
			ContextUsedTokens:  250_000,
			ContextMaxTokens:   200_000,
		}
	}
	if m.inputTokens > 0 {
		return func(yield func(fantasy.StreamPart) bool) {
			yield(fantasy.StreamPart{
				Type:         fantasy.StreamPartTypeFinish,
				FinishReason: fantasy.FinishReasonStop,
				Usage:        fantasy.Usage{InputTokens: m.inputTokens, OutputTokens: 1},
			})
		}, nil
	}
	return m.finishStreamModel.Stream(ctx, call)
}

func testOverflowAgent(t *testing.T, model *overflowStreamModel) (SessionAgent, fakeEnv) {
	t.Helper()
	agent, env, _ := testOverflowAgentWith(t, model, 200_000)
	return agent, env
}

// testOverflowAgentWith builds an agent whose large model is "fake-model"
// on the fake provider, with window as its catalog context window. A zero
// window is what a catalog that never reported one looks like.
func testOverflowAgentWith(t *testing.T, model *overflowStreamModel, window int64) (SessionAgent, fakeEnv, *config.ConfigStore) {
	t.Helper()
	env := testEnv(t)
	store := config.NewTestStore(&config.Config{
		Options: &config.Options{},
		Providers: csync.NewMapFrom(map[string]config.ProviderConfig{
			"fake": {
				ID:     "fake",
				Models: []catwalk.Model{{ID: "fake-model", Name: "Fake", ContextWindow: window, DefaultMaxTokens: 10_000}},
			},
		}),
	})
	probe := fantasy.NewAgentTool("probe", "Return a test result.", func(_ context.Context, _ struct{}, _ fantasy.ToolCall) (fantasy.ToolResponse, error) {
		return fantasy.NewTextResponse("ok"), nil
	})
	large := Model{
		Model:      model,
		CatwalkCfg: catwalk.Model{ContextWindow: window, DefaultMaxTokens: 10_000},
		ModelCfg:   config.SelectedModel{Provider: "fake", Model: "fake-model"},
	}
	small := Model{
		Model:      &finishStreamModel{text: "title"},
		CatwalkCfg: catwalk.Model{ContextWindow: 200_000, DefaultMaxTokens: 10_000},
	}
	agent := NewSessionAgent(SessionAgentOptions{
		// Resolve the large model from the config on every turn, the way
		// the coordinator does, so a window learned at runtime is picked
		// up by the next turn.
		Models: func() ModelSet {
			resolved := large
			if cfg := store.Config().GetModel("fake", "fake-model"); cfg != nil {
				resolved.CatwalkCfg = *cfg
			}
			return ModelSet{Large: resolved, Small: small}
		},
		SystemPrompt: "system",
		Sessions:     env.sessions,
		Messages:     env.messages,
		Tools:        []fantasy.AgentTool{probe},
		Cfg:          store,
	})
	return agent, env, store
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

func TestContextOverflowLearnsUnknownContextWindow(t *testing.T) {
	t.Parallel()

	large := &overflowStreamModel{finishStreamModel: finishStreamModel{text: "recovered"}, limit: 1}
	agent, env, store := testOverflowAgentWith(t, large, 0)

	sess, err := env.sessions.Create(t.Context(), "session")
	require.NoError(t, err)
	_, err = agent.Run(t.Context(), SessionAgentCall{SessionID: sess.ID, Prompt: "Inspect the workspace."})
	require.NoError(t, err)

	learned := store.Config().GetModel("fake", "fake-model")
	require.NotNil(t, learned)
	require.EqualValues(t, 200_000, learned.ContextWindow, "the maximum the provider stated becomes the window")

	// A known window switches the proactive size check on: a later turn
	// whose step fills the window compacts before the provider can reject
	// the request.
	large.inputTokens = 190_000
	_, err = agent.Run(t.Context(), SessionAgentCall{SessionID: sess.ID, Prompt: "Continue."})
	require.NoError(t, err)
	require.Equal(t, 1, large.failed, "the second turn must not need an overflow")

	msgs, err := env.messages.List(t.Context(), sess.ID)
	require.NoError(t, err)
	var summaries int
	for _, msg := range msgs {
		if msg.IsSummaryMessage {
			summaries++
		}
	}
	require.Equal(t, 2, summaries, "one reactive compaction and one proactive")
}
