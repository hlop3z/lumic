package aichat

import (
	"errors"
	"fmt"
)

// ChatError wraps transport failures and provider error responses behind a
// single core-facing error so callers never depend on net/http or any
// provider's error shape.
type ChatError struct {
	Msg        string
	Provider   string
	StatusCode int
	Raw        map[string]any
	// Err is an optional wrapped cause (transport error) for errors.Is/As.
	Err error
}

func (e *ChatError) Error() string {
	if e.Provider != "" && e.StatusCode != 0 {
		return fmt.Sprintf("%s (provider=%s, status=%d)", e.Msg, e.Provider, e.StatusCode)
	}
	if e.Provider != "" {
		return fmt.Sprintf("%s (provider=%s)", e.Msg, e.Provider)
	}
	return e.Msg
}

func (e *ChatError) Unwrap() error { return e.Err }

// ErrInvalidJSON signals the model returned a reply that could not be parsed as
// the requested JSON shape. The HTTP layer maps this to 422.
var ErrInvalidJSON = errors.New("model did not return valid JSON")

// InvalidJSONError carries the raw (unparseable) reply for debugging while
// satisfying errors.Is(err, ErrInvalidJSON).
type InvalidJSONError struct {
	Raw string
}

func (e *InvalidJSONError) Error() string {
	return fmt.Sprintf("%s: %.500s", ErrInvalidJSON.Error(), e.Raw)
}

func (e *InvalidJSONError) Is(target error) bool { return target == ErrInvalidJSON }
