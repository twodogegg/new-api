package middleware

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

const promptHistoryMaxBodyBytes = 512 << 10

// PromptHistoryCapture records one inbound /v1 request after its handler has
// completed. The capture is deliberately outside relay retry code, so channel
// retries cannot create duplicate prompt requests and a storage failure never
// affects the client response.
func PromptHistoryCapture() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !model.IsPromptHistoryLLMEndpoint(c.Request.URL.Path) || c.Request.Method == http.MethodGet {
			c.Next()
			return
		}
		if !common.PromptHistoryEnabled {
			c.Next()
			return
		}
		// Read the shared body storage before downstream cleanup middleware runs.
		// Keep the copy local to this request; the final flag check below drops it
		// if an administrator disables capture while the request is in flight.
		storage, err := common.GetBodyStorage(c)
		if err != nil {
			c.Next()
			return
		}
		rawBody, err := storage.Bytes()
		if err != nil {
			c.Next()
			return
		}
		rawBody = append([]byte(nil), rawBody...)
		c.Next()
		if !common.PromptHistoryEnabled || model.DB == nil {
			return
		}
		if len(bytes.TrimSpace(rawBody)) == 0 {
			return
		}
		var value any
		if common.Unmarshal(rawBody, &value) != nil {
			return
		}
		sanitized := sanitizePromptValue(value)
		encoded, err := common.Marshal(sanitized)
		if err != nil {
			return
		}
		truncated := len(encoded) > promptHistoryMaxBodyBytes
		if truncated {
			encoded = encoded[:promptHistoryMaxBodyBytes]
		}
		blocks := extractPromptBlocks(value)
		summary := ""
		turns := 0
		for _, block := range blocks {
			if block.UserInput {
				turns++
				if summary == "" {
					summary = truncatePromptText(block.Content, 512)
				}
			}
		}
		sessionID := strings.TrimSpace(c.GetHeader("X-Prompt-Session-Id"))
		clientSession := sessionID != ""
		if sessionID == "" {
			if record, ok := value.(map[string]any); ok {
				if previous, ok := record["previous_response_id"].(string); ok && strings.TrimSpace(previous) != "" {
					sessionID = "previous:" + strings.TrimSpace(previous)
				}
			}
		}
		if len(sessionID) > 128 {
			sessionID = sessionID[:128]
		}
		source := "inferred"
		if clientSession {
			source = "client"
		}
		status := "success"
		if c.Writer.Status() >= http.StatusBadRequest {
			status = "failed"
		}
		clientSessionID := ""
		if clientSession {
			clientSessionID = sessionID
		}
		capture := model.PromptCapture{
			SessionKey:      sessionID,
			ClientSessionID: clientSessionID,
			Source:          source,
			UserID:          c.GetInt("id"), TokenID: c.GetInt("token_id"), Username: c.GetString("username"),
			RequestID: c.GetString(common.RequestIdKey), Endpoint: c.Request.URL.Path, ModelName: promptModelName(value), Method: c.Request.Method,
			RawBody: string(encoded), RawBodyTruncated: truncated, PromptSummary: summary, UserTurnCount: turns, Status: status, Blocks: blocks,
		}
		_ = model.CapturePromptRequest(capture)
	}
}

func promptModelName(value any) string {
	if record, ok := value.(map[string]any); ok {
		if modelName, ok := record["model"].(string); ok {
			return modelName
		}
	}
	return ""
}

func truncatePromptText(value string, max int) string {
	value = strings.Join(strings.Fields(value), " ")
	if len(value) <= max {
		return value
	}
	return value[:max] + "…"
}

func sanitizePromptValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(v))
		for key, item := range v {
			lower := strings.ToLower(key)
			if lower == "authorization" || lower == "api_key" || lower == "apikey" || strings.Contains(lower, "api-key") || lower == "access_token" || strings.HasSuffix(lower, "_token") || lower == "cookie" || lower == "set-cookie" || lower == "password" {
				result[key] = "[redacted]"
				continue
			}
			result[key] = sanitizePromptValue(item)
		}
		return result
	case []any:
		result := make([]any, len(v))
		for i := range v {
			result[i] = sanitizePromptValue(v[i])
		}
		return result
	case string:
		if strings.HasPrefix(strings.ToLower(v), "data:") && strings.Contains(v, ";base64,") {
			return fmt.Sprintf("[base64 data omitted, %d chars]", len(v))
		}
		return v
	default:
		return value
	}
}

func extractPromptBlocks(value any) []model.PromptBlockInput {
	var blocks []model.PromptBlockInput
	var visit func(any, string)
	visit = func(item any, inheritedRole string) {
		record, ok := item.(map[string]any)
		if !ok {
			return
		}
		role, _ := record["role"].(string)
		if role == "" {
			role = inheritedRole
		}
		if content, exists := record["content"]; exists {
			extractPromptContent(content, role, &blocks)
		}
		if prompt, ok := record["prompt"].(string); ok && strings.TrimSpace(prompt) != "" {
			blocks = append(blocks, model.PromptBlockInput{Role: "user", Kind: "prompt", Content: prompt, UserInput: true})
		}
		for _, key := range []string{"messages", "input", "contents"} {
			if nested, exists := record[key]; exists {
				switch list := nested.(type) {
				case []any:
					for _, child := range list {
						visit(child, role)
					}
				case map[string]any:
					visit(list, role)
				}
			}
		}
		for _, key := range []string{"parts", "system_instruction"} {
			if nested, exists := record[key]; exists {
				extractPromptContent(nested, role, &blocks)
			}
		}
	}
	visit(value, "")
	return blocks
}

func extractPromptContent(content any, role string, blocks *[]model.PromptBlockInput) {
	userInput := role == "user" && role != "tool_result" && role != "function_call_output"
	switch value := content.(type) {
	case string:
		if strings.TrimSpace(value) != "" {
			*blocks = append(*blocks, model.PromptBlockInput{Role: role, Kind: "text", Content: value, UserInput: userInput})
		}
	case []any:
		for _, item := range value {
			if record, ok := item.(map[string]any); ok {
				kind, _ := record["type"].(string)
				text, _ := record["text"].(string)
				if text == "" {
					text, _ = record["input_text"].(string)
				}
				if text != "" {
					*blocks = append(*blocks, model.PromptBlockInput{Role: role, Kind: kindOrText(kind), Content: text, UserInput: userInput && kind != "tool_result"})
				}
				continue
			}
			if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
				*blocks = append(*blocks, model.PromptBlockInput{Role: role, Kind: "text", Content: text, UserInput: userInput})
			}
		}
	case map[string]any:
		if text, exists := value["text"]; exists {
			extractPromptContent(text, role, blocks)
		}
		if parts, exists := value["parts"]; exists {
			extractPromptContent(parts, role, blocks)
		}
		if nested, exists := value["content"]; exists {
			extractPromptContent(nested, role, blocks)
		}
	}
}

func kindOrText(kind string) string {
	if kind == "" {
		return "text"
	}
	return kind
}
