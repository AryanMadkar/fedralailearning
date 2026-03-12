package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"deflearn/config"

	"go.mongodb.org/mongo-driver/mongo"
)

// Handler holds shared dependencies injected into every handler method.
type Handler struct {
	DB         *mongo.Database
	Config     *config.Config
	HTTPClient *http.Client
}

// New constructs a Handler with all dependencies.
func New(db *mongo.Database, cfg *config.Config) *Handler {
	return &Handler{
		DB:     db,
		Config: cfg,
		HTTPClient: &http.Client{
			Timeout: 120 * time.Second, // training can take a while
		},
	}
}

// callPython is a helper that POSTs JSON to the Python ML server and decodes the response.
func (h *Handler) callPython(ctx context.Context, path string, payload interface{}, result interface{}) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		h.Config.PythonServerURL+path, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := h.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("http call to python server: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response body: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("python server returned %d: %s", resp.StatusCode, string(respBytes))
	}

	if result != nil {
		if err := json.Unmarshal(respBytes, result); err != nil {
			return fmt.Errorf("unmarshal python response: %w", err)
		}
	}

	return nil
}

// dbCtx returns a context with a 10-second timeout for DB operations.
func dbCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 10*time.Second)
}
