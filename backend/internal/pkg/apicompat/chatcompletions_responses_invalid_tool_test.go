package apicompat

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestChatResponsesInvalidToolCannotBecomeExecutable(t *testing.T) {
	for _, tc := range []struct{ name, args, finish, status string }{
		{"write", `{"value":"secret`, "tool_calls", "failed"},
		{"empty", "", "length", "incomplete"},
		{"null", "null", "tool_calls", "failed"},
		{"tool_search", `{"query":"secret`, "length", "incomplete"},
		{"custom", `{"input":"secret`, "tool_calls", "failed"},
		{"custom", "partial freeform", "length", "incomplete"},
	} {
		t.Run(tc.name+"/"+tc.finish, func(t *testing.T) {
			calls := []ChatToolCall{{ID: "secret_call", Function: ChatFunctionCall{Name: tc.name, Arguments: tc.args}}}
			usage := &ChatUsage{CompletionTokens: 8192}
			state := NewChatCompletionsToResponsesStreamState("deepseek-test")
			state.CustomTools = map[string]bool{"custom": true}
			state.ToolSearchDeclared = true
			ChatCompletionsChunkToResponsesEvents(&ChatCompletionsChunk{Choices: []ChatChunkChoice{{Delta: ChatDelta{ToolCalls: calls}, FinishReason: &tc.finish}}, Usage: usage}, state)
			events := FinalizeChatCompletionsResponsesStream(state)
			require.Len(t, events, 1)
			require.Equal(t, "response."+tc.status, events[0].Type)
			require.Empty(t, FinalizeChatCompletionsResponsesStream(state))
			buffered, err := ChatCompletionsResponseToResponsesChecked(&ChatCompletionsResponse{Choices: []ChatChoice{{Message: ChatMessage{ToolCalls: calls}, FinishReason: tc.finish}}, Usage: usage}, state.Model, state.CustomTools, nil, true, nil)
			require.ErrorIs(t, err, ErrInvalidChatToolArguments)
			for _, r := range []*ResponsesResponse{events[0].Response, buffered} {
				require.Equal(t, tc.status, r.Status)
				require.NotNil(t, r.Output)
				require.Empty(t, r.Output)
				require.Equal(t, 8192, r.Usage.OutputTokens)
				if r.Status == "failed" {
					require.NotNil(t, r.Error)
					require.NotContains(t, r.Error.Message, "secret")
				} else {
					require.Nil(t, r.Error)
					require.Equal(t, "max_output_tokens", r.IncompleteDetails.Reason)
				}
			}
		})
	}
}
