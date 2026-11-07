package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
)

// requestWiroTaskPrompt uses Wiro's native finite-task endpoint, whose image
// input support is independent of the Direct LLM Gateway's capabilities.
func requestWiroTaskPrompt(ctx context.Context, client *http.Client, optimizer kitdto.TaskPromptOptimizer, userContent any) (string, error) {
	channelID, err := strconv.Atoi(strings.TrimSpace(os.Getenv("H3_OPTIMIZER_WIRO_CHANNEL_ID")))
	if err != nil || channelID <= 0 {
		return "", errors.New("invalid optimizer Wiro channel configuration")
	}
	channel, err := model.GetChannelById(channelID, true)
	if err != nil || channel.Status != common.ChannelStatusEnabled {
		return "", errors.New("optimizer Wiro channel unavailable")
	}
	credential, _, keyErr := channel.GetNextEnabledKey()
	if keyErr != nil {
		return "", errors.New("optimizer Wiro channel has no available credential")
	}
	keys := strings.Split(credential, "|")
	if len(keys) == 1 && strings.Contains(keys[0], ":") {
		keys = strings.Split(keys[0], ":")
	}
	if len(keys) > 2 || len(keys) == 0 || strings.TrimSpace(keys[0]) == "" {
		return "", errors.New("invalid optimizer Wiro credentials")
	}
	var prompt string
	images := []string{}
	switch content := userContent.(type) {
	case string:
		prompt = content
	case []TaskPromptOptimizerContentPart:
		for _, part := range content {
			if part.ImageURL != nil {
				images = append(images, part.ImageURL.URL)
			} else if part.Type == "text" {
				prompt += part.Text
			}
		}
	default:
		return "", errors.New("unsupported optimizer input")
	}
	if strings.TrimSpace(prompt) == "" {
		return "", errors.New("empty optimizer prompt")
	}
	for _, image := range images {
		if !strings.HasPrefix(image, "https://") {
			return "", errors.New("optimizer reference images require public HTTPS URLs")
		}
	}
	payload := map[string]any{"prompt": prompt, "systemInstructions": optimizer.SystemPrompt}
	if len(images) > 0 {
		payload["inputImage"] = images
	}
	encoded, err := common.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.wiro.ai/v1/Run/deepseek/v4-1-flash/sync", bytes.NewReader(encoded))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", keys[0])
	if len(keys) == 2 {
		nonceBytes := make([]byte, 8)
		if _, err := rand.Read(nonceBytes); err != nil {
			return "", err
		}
		nonce := strconv.FormatUint(uint64(nonceBytes[0])<<40|uint64(nonceBytes[1])<<32|uint64(nonceBytes[2])<<24|uint64(nonceBytes[3])<<16|uint64(nonceBytes[4])<<8|uint64(nonceBytes[5]), 10)
		mac := hmac.New(sha256.New, []byte(keys[0]))
		_, _ = mac.Write([]byte(keys[1] + nonce))
		req.Header.Set("x-nonce", nonce)
		req.Header.Set("x-signature", hex.EncodeToString(mac.Sum(nil)))
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", errors.New("optimizer Wiro request failed")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxTaskPromptOptimizerResponseBytes+1))
	if err != nil || len(raw) > maxTaskPromptOptimizerResponseBytes {
		return "", errors.New("optimizer Wiro response unreadable or too large")
	}
	var result struct {
		Result   bool `json:"result"`
		Tasklist []struct {
			Status  string `json:"status"`
			Pexit   any    `json:"pexit"`
			Outputs []struct {
				Content struct {
					FinishReason string `json:"finishreason"`
					Segments     []struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"segments"`
				} `json:"content"`
			} `json:"outputs"`
		} `json:"tasklist"`
	}
	if err := common.Unmarshal(raw, &result); err != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 || !result.Result || len(result.Tasklist) == 0 {
		return "", fmt.Errorf("optimizer Wiro Run failed (HTTP %d)", resp.StatusCode)
	}
	task := result.Tasklist[0]
	if task.Status != "task_postprocess_end" || fmt.Sprint(task.Pexit) != "0" {
		return "", errors.New("optimizer Wiro task did not succeed")
	}
	var answer strings.Builder
	for _, output := range task.Outputs {
		reason := output.Content.FinishReason
		if reason != "" && reason != "stop" {
			return "", fmt.Errorf("optimizer Wiro completion ended with %s", reason)
		}
		for _, segment := range output.Content.Segments {
			if segment.Type == "answer" {
				answer.WriteString(segment.Text)
			}
		}
	}
	value := unwrapOptimizedPrompt(answer.String())
	if value == "" || utf8.RuneCountInString(value) > maxTaskPromptOptimizerChars {
		return "", errors.New("optimizer Wiro returned an empty or oversized answer")
	}
	return value, nil
}
