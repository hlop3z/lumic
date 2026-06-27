package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/hlop3z/lumic/aichat"
	"github.com/hlop3z/lumic/config"
)

// Server holds the dependencies for the HTTP handlers.
type Server struct {
	pool *Pool
	cfg  *config.Config
	now  func() time.Time
}

// NewServer wires handlers to a provider pool + config.
func NewServer(pool *Pool, cfg *config.Config) *Server {
	return &Server{pool: pool, cfg: cfg, now: time.Now}
}

// --- POST /v1/chat --------------------------------------------------------- //

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	var dto chatRequestDTO
	if !decodeJSON(w, r, &dto) {
		return
	}
	provider := firstNonEmpty(dto.Provider, s.cfg.Defaults.Provider)
	if provider == "" {
		writeError(w, http.StatusBadRequest, &aichat.ChatError{Msg: "no provider specified and no default configured"})
		return
	}
	if len(dto.Messages) == 0 {
		writeError(w, http.StatusBadRequest, &aichat.ChatError{Msg: "messages must not be empty"})
		return
	}

	ad, _, err := s.pool.AdapterFor(provider, dto.BaseURL, dto.APIKey)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	req := aichat.ChatRequest{
		Messages:    dto.Messages,
		Model:       dto.Model,
		Temperature: s.coalesceTemperature(dto.Temperature),
		MaxTokens:   s.coalesceMaxTokens(dto.MaxTokens),
		Extra:       dto.Extra,
		JSON:        dto.JSON,
		JSONSchema:  dto.Schema,
	}

	start := time.Now()
	resp, err := ad.Complete(r.Context(), req)
	durMS := time.Since(start).Milliseconds()
	if err != nil {
		writeChatError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, chatResponseDTO{
		Content:      resp.Content,
		Model:        resp.Model,
		FinishReason: resp.FinishReason,
		Usage:        usageOrZero(resp.Usage),
		DurationMS:   durMS,
	})
}

// --- POST /v1/ask ---------------------------------------------------------- //

func (s *Server) handleAsk(w http.ResponseWriter, r *http.Request) {
	var dto askRequestDTO
	if !decodeJSON(w, r, &dto) {
		return
	}
	provider := firstNonEmpty(dto.Provider, s.cfg.Defaults.Provider)
	if provider == "" {
		writeError(w, http.StatusBadRequest, &aichat.ChatError{Msg: "no provider specified and no default configured"})
		return
	}
	if dto.UserPrompt == "" {
		writeError(w, http.StatusBadRequest, &aichat.ChatError{Msg: "user_prompt must not be empty"})
		return
	}
	if dto.Format.Shape == "" && dto.Format.Schema == nil {
		writeError(w, http.StatusBadRequest, &aichat.ChatError{Msg: "format.shape or format.schema is required"})
		return
	}

	ad, _, err := s.pool.AdapterFor(provider, dto.BaseURL, dto.APIKey)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	format := aichat.Format{
		Shape:    dto.Format.Shape,
		Schema:   dto.Format.Schema,
		Template: dto.Format.Template,
	}
	opts := []aichat.AskOption{
		aichat.WithAskSystem(dto.System...),
	}
	if dto.Model != "" {
		opts = append(opts, aichat.WithAskModel(dto.Model))
	}
	if t := s.coalesceTemperature(dto.Temperature); t != nil {
		opts = append(opts, aichat.WithAskTemperature(*t))
	}
	if mt := s.coalesceMaxTokens(dto.MaxTokens); mt != nil {
		opts = append(opts, aichat.WithAskMaxTokens(*mt))
	}
	if dto.Extra != nil {
		opts = append(opts, aichat.WithAskExtra(dto.Extra))
	}

	var data any
	start := time.Now()
	resp, err := aichat.AskFull(r.Context(), ad, dto.UserPrompt, format, &data, opts...)
	durMS := time.Since(start).Milliseconds()
	if err != nil {
		writeChatError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, askResponseDTO{
		Data:       data,
		Model:      resp.Model,
		Usage:      usageOrZero(resp.Usage),
		DurationMS: durMS,
	})
}

// --- GET /v1/models -------------------------------------------------------- //

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	provider := r.URL.Query().Get("provider")
	now := s.now()

	if provider != "" {
		if r.URL.Query().Get("refresh") == "1" {
			s.pool.InvalidateModels(provider)
		}
		models, err := s.pool.ListModelsCached(r.Context(), provider, now)
		if err != nil {
			writeChatError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"provider": provider, "models": toModelDTOs(models)})
		return
	}

	// Fan out across all configured providers; partial failures are reported
	// per provider rather than failing the whole request.
	out := map[string]any{}
	errs := map[string]string{}
	for name := range s.cfg.Providers {
		models, err := s.pool.ListModelsCached(r.Context(), name, now)
		if err != nil {
			errs[name] = err.Error()
			continue
		}
		out[name] = toModelDTOs(models)
	}
	resp := map[string]any{"providers": out}
	if len(errs) > 0 {
		resp["errors"] = errs
	}
	writeJSON(w, http.StatusOK, resp)
}

// --- GET /v1/providers ----------------------------------------------------- //

func (s *Server) handleProviders(w http.ResponseWriter, r *http.Request) {
	out := make([]providerDTO, 0, len(s.cfg.Providers))
	for name, pc := range s.cfg.Providers {
		out = append(out, providerDTO{Name: name, DefaultModel: pc.DefaultModel, BaseURL: pc.BaseURL})
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": out})
}

// --- GET /healthz, /readyz ------------------------------------------------- //

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- helpers --------------------------------------------------------------- //

func (s *Server) coalesceTemperature(req *float64) *float64 {
	if req != nil {
		return req
	}
	return s.cfg.Defaults.Temperature
}

func (s *Server) coalesceMaxTokens(req *int) *int {
	if req != nil {
		return req
	}
	return s.cfg.Defaults.MaxTokens
}

// usageOrZero guarantees a non-nil Usage so the field is always present in the
// response, even if a provider omits token accounting.
func usageOrZero(u *aichat.Usage) *aichat.Usage {
	if u == nil {
		return &aichat.Usage{}
	}
	return u
}

func toModelDTOs(models []aichat.Model) []modelDTO {
	out := make([]modelDTO, 0, len(models))
	for _, m := range models {
		out = append(out, modelDTO{ID: m.ID, Provider: m.Provider, Created: m.Created})
	}
	return out
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, &aichat.ChatError{Msg: "invalid JSON body: " + err.Error()})
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	body := errorDTO{Error: errorBody{Message: err.Error(), Status: status}}
	var ce *aichat.ChatError
	if errors.As(err, &ce) {
		body.Error.Provider = ce.Provider
	}
	writeJSON(w, status, body)
}

// writeChatError maps an aichat error onto the right HTTP status.
func writeChatError(w http.ResponseWriter, err error) {
	// Invalid JSON from the model → 422 with the raw reply.
	if errors.Is(err, aichat.ErrInvalidJSON) {
		var ije *aichat.InvalidJSONError
		raw := ""
		if errors.As(err, &ije) {
			raw = ije.Raw
		}
		writeJSON(w, http.StatusUnprocessableEntity, errorDTO{Error: errorBody{
			Message: "model did not return valid JSON",
			Status:  http.StatusUnprocessableEntity,
			Raw:     raw,
		}})
		return
	}

	var ce *aichat.ChatError
	if errors.As(err, &ce) {
		status := http.StatusBadGateway // transport / upstream failure default
		switch {
		case errors.Is(ce.Err, context.DeadlineExceeded) || errors.Is(ce.Err, context.Canceled):
			status = http.StatusGatewayTimeout
		case ce.StatusCode >= 400:
			status = ce.StatusCode // propagate upstream status (e.g. 429)
		}
		writeJSON(w, status, errorDTO{Error: errorBody{
			Message:  ce.Msg,
			Provider: ce.Provider,
			Status:   status,
		}})
		return
	}

	writeError(w, http.StatusInternalServerError, err)
}
