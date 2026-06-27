package aichat

import "context"

// ChatClient is the contract the application core depends on for chat
// completion and model discovery. The HTTP adapter (AIChatAdapter) is the only
// implementation; everything above this seam depends only on this interface.
type ChatClient interface {
	// Complete sends request to the configured provider and returns the reply.
	// Returns a *ChatError on any transport or provider failure.
	Complete(ctx context.Context, request ChatRequest) (ChatResponse, error)

	// ListModels returns the provider's model catalog.
	ListModels(ctx context.Context) ([]Model, error)
}
