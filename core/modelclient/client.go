// Package modelclient adapts model provider requests to routing.Client.
package modelclient

import (
	"context"
	"net/http"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/DengNaichen/mcp-gateway/core/routing"
)

type Client struct {
	settings Settings
	key      func() string
	client   decisionsClient
}

// New builds a stateless model client. The optional key callback is read once
// per operation. The transport applies to every request, including retries.
func New(s Settings, key func() string, transport http.RoundTripper) *Client {
	if key == nil {
		key = func() string { return "" }
	}
	if s.TimeoutSeconds <= 0 {
		s.TimeoutSeconds = 45
	}
	client := defaultClient()
	client.transport = transport
	return &Client{settings: s, key: key, client: client}
}

var _ routing.Client = (*Client)(nil)

func (m *Client) Decisions(ctx context.Context, input string, instructions []string) (routing.Answers, error) {
	trace.SpanFromContext(ctx).SetAttributes(attribute.String("gen_ai.request.model", m.settings.Model))
	a, err := m.client.askDecisions(ctx, m.settings, m.key(), input, instructions)
	return routing.Answers{Status: a.Status, Relevance: a.Relevance, Usage: routing.Usage(a.Usage)}, err
}
func (m *Client) Choose(ctx context.Context, input, instructions string, choices []routing.Choice) (routing.ChoiceAnswer, routing.Usage, error) {
	trace.SpanFromContext(ctx).SetAttributes(attribute.String("gen_ai.request.model", m.settings.Model))
	cs := make([]Choice, len(choices))
	for i, c := range choices {
		cs[i] = Choice(c)
	}
	a, usage, err := m.client.askChoice(ctx, choiceRequest{Settings: m.settings, Key: m.key(), Input: input, Instructions: instructions, Choices: cs})
	return routing.ChoiceAnswer{Choice: a.Choice, Probabilities: a.Probabilities}, routing.Usage(usage), err
}
