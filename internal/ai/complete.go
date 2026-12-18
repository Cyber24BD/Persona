package ai

import (
	"context"
	"errors"
	"strings"
)

// Complete asks the default provider for a one-shot text answer without tools.
// It is used for generated report summaries.
func (s *Service) Complete(ctx context.Context, system, prompt string) (string, error) {
	prov, err := s.defaultProvider()
	if err != nil {
		return "", err
	}
	model := strings.TrimSpace(prov.DefaultModel)
	if model == "" {
		return "", errors.New("the default provider has no default model")
	}
	req := chatRequest{
		Model: model,
		Messages: []requestMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: prompt},
		},
	}
	content, _, err := streamChat(ctx, prov.BaseURL, s.providerKey(prov), req, nil)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(content), nil
}
