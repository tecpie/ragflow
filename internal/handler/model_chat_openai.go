// Copyright 2026 The InfiniFlow Authors. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"ragflow/internal/common"
	"ragflow/internal/entity/models"
)

type openAIModelRequest struct {
	ModelID             string           `json:"model_id"`
	Messages            []models.Message `json:"messages"`
	Tools               []map[string]any `json:"tools"`
	ToolChoice          any              `json:"tool_choice"`
	Stream              bool             `json:"stream"`
	MaxTokens           *int             `json:"max_tokens"`
	MaxCompletionTokens *int             `json:"max_completion_tokens"`
	Temperature         *float64         `json:"temperature"`
	TopP                *float64         `json:"top_p"`
	PresencePenalty     *float64         `json:"presence_penalty"`
	FrequencyPenalty    *float64         `json:"frequency_penalty"`
	Stop                any              `json:"stop"`
	EnableThinking      *bool            `json:"enable_thinking"`
	ReasoningEffort     *string          `json:"reasoning_effort"`
	Verbosity           *string          `json:"verbosity"`
	N                   *int             `json:"n"`
	ResponseFormat      *struct {
		Type string `json:"type"`
	} `json:"response_format"`
	StreamOptions struct {
		IncludeUsage bool `json:"include_usage"`
	} `json:"stream_options"`
}

func (r *openAIModelRequest) chatConfig() (*models.ChatConfig, error) {
	if strings.TrimSpace(r.ModelID) == "" {
		return nil, errors.New("model_id is required")
	}
	if len(r.Messages) == 0 {
		return nil, errors.New("messages is required")
	}
	for i, msg := range r.Messages {
		switch msg.Role {
		case "system", "developer", "user", "assistant":
		case "tool":
			if msg.ToolCallID == "" {
				return nil, fmt.Errorf("messages[%d].tool_call_id is required", i)
			}
		default:
			return nil, fmt.Errorf("messages[%d].role is invalid", i)
		}
	}
	if r.N != nil && *r.N != 1 {
		return nil, errors.New("only n=1 is supported")
	}
	cfg := &models.ChatConfig{
		Stream: &r.Stream, Vision: new(true), Thinking: r.EnableThinking,
		RequireThinkingOff: r.EnableThinking != nil && !*r.EnableThinking,
		Effort:             r.ReasoningEffort, Verbosity: r.Verbosity,
		MaxTokens: r.MaxTokens, Temperature: r.Temperature, TopP: r.TopP,
		PresencePenalty: r.PresencePenalty, FrequencyPenalty: r.FrequencyPenalty,
	}
	if r.ResponseFormat != nil {
		switch r.ResponseFormat.Type {
		case "json_object":
			cfg.JSONMode = new(true)
		case "text":
		default:
			return nil, errors.New("response_format must be text or json_object")
		}
	}
	if r.MaxCompletionTokens != nil {
		cfg.MaxTokens = r.MaxCompletionTokens
	}
	if cfg.MaxTokens != nil && *cfg.MaxTokens <= 0 {
		return nil, errors.New("token limit must be positive")
	}
	if r.Stop != nil {
		if stop, ok := r.Stop.(string); ok {
			cfg.Stop = &[]string{stop}
		} else if stops, ok := parseStringSlice(r.Stop); ok {
			cfg.Stop = &stops
		} else {
			return nil, errors.New("stop must be a string or an array of strings")
		}
	}
	if len(r.Tools) != 0 {
		cfg.Tools = r.Tools
	}
	switch choice := r.ToolChoice.(type) {
	case nil:
	case string:
		if choice != "auto" && choice != "none" && choice != "required" {
			return nil, errors.New("invalid tool_choice")
		}
		cfg.ToolChoice = &choice
	case map[string]any:
		fn, _ := choice["function"].(map[string]any)
		name, _ := fn["name"].(string)
		if choice["type"] != "function" || name == "" {
			return nil, errors.New("tool_choice must name a function")
		}
		cfg.ToolChoice, cfg.ToolChoiceValue = &name, choice
	default:
		return nil, errors.New("invalid tool_choice")
	}
	return cfg, nil
}

func (h *ProviderHandler) openAIModelChat(c *gin.Context, usage *common.ModelUsage) {
	var req openAIModelRequest
	if err := c.ShouldBindBodyWithJSON(&req); err != nil {
		writeOpenAICompatError(c, common.NewCodedError(common.CodeBadRequest, err.Error()))
		return
	}
	cfg, err := req.chatConfig()
	if err != nil {
		writeOpenAICompatError(c, common.NewCodedError(common.CodeBadRequest, err.Error()))
		return
	}
	clearResponseWriteDeadline(c)
	completion := modelCompletion{
		ID: "chatcmpl-" + common.GenerateToken(), Model: req.ModelID, Created: time.Now().Unix(),
		Object: "chat.completion",
	}
	var sender func(*string, *string) error
	var streamedTools bool
	if req.Stream {
		completion.Object = "chat.completion.chunk"
		cfg.OnToolCallDelta = func(calls []any) error {
			streamedTools = true
			return completion.send(c, gin.H{"tool_calls": calls}, nil)
		}
		sender = func(content, reasoning *string) error {
			delta := gin.H{}
			if content != nil && *content != "" && *content != "[DONE]" {
				delta["content"] = *content
			}
			if reasoning != nil && *reasoning != "" {
				delta["reasoning_content"] = *reasoning
			}
			if len(delta) == 0 {
				return nil
			}
			return completion.send(c, delta, nil)
		}
	}
	response, code, err := h.modelCallService.ChatToModel(c.Request.Context(), req.ModelID, req.Messages, cfg, usage, sender)
	if err != nil {
		status, kind := openAICompatErrorResponse(code)
		var upstream *models.APIStatusError
		if errors.As(err, &upstream) {
			switch {
			case upstream.Status == http.StatusTooManyRequests:
				status, kind = http.StatusTooManyRequests, "rate_limit_error"
			case models.IsRequestRejected(err):
				status, kind = upstream.Status, "invalid_request_error"
			default:
				status, kind = http.StatusBadGateway, "upstream_error"
			}
		}
		payload := gin.H{"error": gin.H{"type": kind, "message": common.RedactAgentEventText(err.Error())}}
		if !c.Writer.Written() {
			c.JSON(status, payload)
			return
		}
		if err := writeOpenAICompatSSE(c, payload); err != nil {
			_ = c.Error(err)
			return
		}
	} else if !req.Stream {
		message := gin.H{"role": "assistant", "content": response.Answer}
		if response.ReasonContent != nil && *response.ReasonContent != "" {
			message["reasoning_content"] = *response.ReasonContent
		}
		if len(response.ToolCalls) != 0 {
			message["tool_calls"] = response.ToolCalls
			if response.Answer == nil || *response.Answer == "" {
				message["content"] = nil
			}
		}
		completion.Usage = response.Usage
		completion.Choices = []gin.H{{"index": 0, "message": message, "finish_reason": modelFinishReason(cfg, len(response.ToolCalls) > 0)}}
		c.JSON(http.StatusOK, completion)
		return
	} else if !c.Writer.Written() && (cfg.ToolCallsResult == nil || len(*cfg.ToolCallsResult) == 0) &&
		(cfg.FinishReason == "" || cfg.FinishReason == "stop") {
		c.JSON(http.StatusBadGateway, gin.H{"error": gin.H{"type": "upstream_error", "message": "empty model stream"}})
		return
	} else if err := completion.finish(c, cfg, streamedTools, req.StreamOptions.IncludeUsage); err != nil {
		_ = c.Error(err)
		return
	}
	if _, err := c.Writer.WriteString("data: [DONE]\n\n"); err != nil {
		_ = c.Error(err)
		return
	}
	c.Writer.Flush()
}

type modelCompletion struct {
	ID      string             `json:"id"`
	Model   string             `json:"model"`
	Created int64              `json:"created"`
	Object  string             `json:"object"`
	Choices []gin.H            `json:"choices"`
	Usage   *models.TokenUsage `json:"usage,omitempty"`
}

func modelFinishReason(cfg *models.ChatConfig, hasTools bool) string {
	if cfg.FinishReason != "" {
		return cfg.FinishReason
	}
	if hasTools {
		return "tool_calls"
	}
	return "stop"
}

func (m modelCompletion) send(c *gin.Context, delta gin.H, finish any) error {
	// Delay committing HTTP 200 until actual output so resolution and upstream
	// failures before the first token can still return an HTTP error.
	if !c.Writer.Written() {
		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("X-Accel-Buffering", "no")
		delta["role"] = "assistant"
	}
	m.Choices = []gin.H{{"index": 0, "delta": delta, "finish_reason": finish}}
	return writeOpenAICompatSSE(c, m)
}

func (m modelCompletion) finish(c *gin.Context, cfg *models.ChatConfig, streamedTools, includeUsage bool) error {
	// Native-protocol drivers may publish completed calls only. Do not replay
	// calls already delivered as fragments by the shared streaming parser.
	if !streamedTools && cfg.ToolCallsResult != nil && len(*cfg.ToolCallsResult) > 0 {
		calls := make([]map[string]any, len(*cfg.ToolCallsResult))
		for i, call := range *cfg.ToolCallsResult {
			calls[i] = maps.Clone(call)
			calls[i]["index"] = i
		}
		if err := m.send(c, gin.H{"tool_calls": calls}, nil); err != nil {
			return err
		}
		streamedTools = true
	}
	if err := m.send(c, gin.H{}, modelFinishReason(cfg, streamedTools)); err != nil {
		return err
	}
	if includeUsage && cfg.UsageResult != nil {
		m.Choices = []gin.H{}
		m.Usage = cfg.UsageResult
		return writeOpenAICompatSSE(c, m)
	}
	return nil
}
