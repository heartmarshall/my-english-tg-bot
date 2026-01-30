package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

type BackendClient struct {
	url        string
	httpClient *http.Client
	log        *slog.Logger
}

func NewBackendClient(url string, log *slog.Logger) *BackendClient {
	if log == nil {
		log = slog.Default()
	}
	return &BackendClient{
		url: url,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		log: log,
	}
}

// Структура для GraphQL запроса
type gqlRequest struct {
	Query     string                 `json:"query"`
	Variables map[string]interface{} `json:"variables"`
}

// Структура для GraphQL ответа (нам нужно проверить только ошибки)
type gqlResponse struct {
	Data   interface{} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

const addToInboxMutation = `
mutation AddToInbox($text: String!, $context: String) {
    addToInbox(text: $text, context: $context) {
        id
    }
}
`

// AddToInbox сохраняет слово/фразу в Inbox. userContext — необязательный контекст
// (пример предложения или пояснение) от пользователя.
func (c *BackendClient) AddToInbox(text string, sourceInfo string, userContext string) error {
	ctx := fmt.Sprintf("Telegram: %s", sourceInfo)
	if userContext != "" {
		ctx += ". Context: " + userContext
	}
	reqBody := gqlRequest{
		Query: addToInboxMutation,
		Variables: map[string]interface{}{
			"text":    text,
			"context": ctx,
		},
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		c.log.Error("failed to marshal AddToInbox request", "error", err, "source", sourceInfo)
		return fmt.Errorf("marshal request: %w", err)
	}

	c.log.Debug("sending AddToInbox request to backend",
		"url", c.url,
		"source", sourceInfo,
		"body_size", len(bodyBytes),
	)

	req, err := http.NewRequest("POST", c.url, bytes.NewBuffer(bodyBytes))
	if err != nil {
		c.log.Error("failed to create AddToInbox request", "error", err)
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	start := time.Now()
	resp, err := c.httpClient.Do(req)
	duration := time.Since(start)
	if err != nil {
		c.log.Error("AddToInbox HTTP request failed",
			"error", err,
			"url", c.url,
			"duration_ms", duration.Milliseconds(),
		)
		return fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	c.log.Debug("AddToInbox response received",
		"status_code", resp.StatusCode,
		"duration_ms", duration.Milliseconds(),
	)

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		c.log.Error("backend returned non-OK status",
			"status_code", resp.StatusCode,
			"response_preview", truncate(string(body), 200),
		)
		return fmt.Errorf("backend returned status: %d", resp.StatusCode)
	}

	var gqlResp gqlResponse
	if err := json.NewDecoder(resp.Body).Decode(&gqlResp); err != nil {
		c.log.Error("failed to decode AddToInbox response", "error", err)
		return fmt.Errorf("decode response: %w", err)
	}

	if len(gqlResp.Errors) > 0 {
		msg := gqlResp.Errors[0].Message
		c.log.Error("backend returned GraphQL error", "error", msg, "source", sourceInfo)
		return fmt.Errorf("graphql error: %s", msg)
	}

	c.log.Info("AddToInbox completed successfully",
		"source", sourceInfo,
		"duration_ms", duration.Milliseconds(),
	)
	return nil
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
