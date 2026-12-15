// Copyright 2026 The InfiniFlow Authors. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"ragflow/internal/entity"
	"ragflow/internal/permission"
	"ragflow/internal/permission/testsupport"
	"ragflow/internal/service"
)

func setupModelChat(t *testing.T, modelType entity.ModelType, upstream http.HandlerFunc) http.Handler {
	t.Helper()
	t.Setenv("ALLOW_ANY_HOST", "true")
	llm := httptest.NewServer(upstream)
	t.Cleanup(llm.Close)
	db := setupProviderHandlerTestDB(t)
	useProviderHandlerTestDB(t, db)
	seedProviderHandlerModel(t, db)
	if err := testsupport.PrepareEnterprisePermissionFixture(db, "tenant-1", "user-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&entity.TenantModelInstance{}).Where("id = ?", "instance-1").
		Update("extra", fmt.Sprintf(`{"base_url":"%s/v1"}`, llm.URL)).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&entity.TenantModel{}).Where("id = ?", "model-1").Update("model_type", int(modelType)).Error; err != nil {
		t.Fatal(err)
	}
	handler := NewProviderHandler(nil, service.NewModelProviderService(), service.NewModelCallService())
	engine := gin.New()
	engine.POST("/api/v1/chat/to-model", func(c *gin.Context) {
		c.Request = c.Request.WithContext(permission.WithIdentity(c.Request.Context(), "user-1", "tenant-1"))
		handler.ChatToModel(c)
	})
	return engine
}

func TestChatToModelOpenAIHistoryAndTools(t *testing.T) {
	const request = `{
		"response_protocol":"openai","model_id":"model-1","max_tokens":37,"temperature":0,"top_p":0.75,"enable_thinking":true,
		"response_format":{"type":"json_object"},
		"messages":[{"role":"system","content":"rules"},{"role":"user","content":[{"type":"text","text":"what?"},{"type":"image_url","image_url":{"url":"data:image/png;base64,AA=="}}]},
			{"role":"assistant","content":null,"tool_calls":[{"id":"previous","type":"function","function":{"name":"lookup","arguments":"{}"}}]},
			{"role":"tool","tool_call_id":"previous","name":"lookup","content":"result"}],
		"tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object"}}}],
		"tool_choice":{"type":"function","function":{"name":"lookup"}}
	}`
	var want map[string]any
	if err := json.Unmarshal([]byte(request), &want); err != nil {
		t.Fatal(err)
	}
	engine := setupModelChat(t, entity.ModelTypeImage2Text, func(w http.ResponseWriter, r *http.Request) {
		var got map[string]any
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
			return
		}
		for _, key := range []string{"messages", "tools", "tool_choice", "response_format", "max_tokens", "temperature", "top_p"} {
			if !reflect.DeepEqual(got[key], want[key]) {
				t.Errorf("%s = %#v, want %#v", key, got[key], want[key])
			}
		}
		if got["model"] != "gpt-test" || got["stream"] != false || got["response_protocol"] != nil || !reflect.DeepEqual(got["thinking"], map[string]any{"type": "enabled"}) {
			t.Errorf("driver request: %v", got)
		}
		fmt.Fprint(w, `{"choices":[{"finish_reason":"tool_calls","message":{"content":null,"tool_calls":[{"id":"next","type":"function","function":{"name":"lookup","arguments":"{}"}}]}}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`)
	})
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/chat/to-model", strings.NewReader(request)))
	body := decodeProviderHandlerResponse(t, w)
	if w.Code != 200 || body["object"] != "chat.completion" || body["model"] != "model-1" || body["code"] != nil {
		t.Fatalf("response %d: %s", w.Code, w.Body)
	}
	choice := body["choices"].([]any)[0].(map[string]any)
	message := choice["message"].(map[string]any)
	if message["role"] != "assistant" || choice["finish_reason"] != "tool_calls" || message["tool_calls"].([]any)[0].(map[string]any)["id"] != "next" || body["usage"].(map[string]any)["total_tokens"] != float64(3) {
		t.Fatalf("unexpected completion: %s", w.Body)
	}
}

func TestChatToModelOpenAIStreamFlushesToolFragments(t *testing.T) {
	received := make(chan struct{})
	engine := setupModelChat(t, entity.ModelTypeChat, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_a","type":"function","function":{"name":"lookup","arguments":"{"}}]}}]}`)
		fmt.Fprintln(w)
		w.(http.Flusher).Flush()
		select {
		case <-received:
		case <-time.After(5 * time.Second):
			t.Error("first tool delta buffered until the end")
			return
		}
		fmt.Fprint(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"}"}}]}}]}

data: {"choices":[{"delta":{},"finish_reason":"tool_calls"}]}

data: {"choices":[],"usage":{"prompt_tokens":3,"completion_tokens":4,"total_tokens":7}}

data: [DONE]

`)
	})
	api := httptest.NewServer(engine)
	defer api.Close()
	req := `{"response_protocol":"openai","model_id":"model-1","stream":true,"stream_options":{"include_usage":true},"messages":[{"role":"user","content":"lookup"}],"tools":[{"type":"function","function":{"name":"lookup"}}],"tool_choice":"auto"}`
	resp, err := api.Client().Post(api.URL+"/api/v1/chat/to-model", "application/json", strings.NewReader(req))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	reader := bufio.NewReader(resp.Body)
	first, err := reader.ReadString('\n')
	close(received)
	if err != nil || resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") || !strings.Contains(first, `"id":"call_a"`) || !strings.Contains(first, `"role":"assistant"`) {
		t.Fatalf("status=%d first=%s err=%v", resp.StatusCode, first, err)
	}
	rest, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	body := first + string(rest)
	if strings.Count(body, `"object":"chat.completion.chunk"`) != 4 || strings.Count(body, `"arguments"`) != 2 || !strings.Contains(body, `"finish_reason":"tool_calls"`) || !strings.Contains(body, `"total_tokens":7`) || !strings.HasSuffix(body, "data: [DONE]\n\n") {
		t.Fatalf("invalid stream: %s", body)
	}
}

func TestChatToModelOpenAIErrors(t *testing.T) {
	engine := setupModelChat(t, entity.ModelTypeChat, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\ndata: {\"error\":{\"message\":\"model interrupted\"}}\n\n")
	})
	for _, tc := range []struct {
		body string
		code int
		want string
	}{
		{`{"response_protocol":"openai","messages":[]}`, 400, "model_id"},
		{`{"response_protocol":"openai","model_id":"model-1","messages":[{"role":"tool","content":"value"}]}`, 400, "tool_call_id"},
		{`{"response_protocol":"openai","model_id":"missing","messages":[{"role":"user","content":"x"}],"stream":true}`, 404, "not_found_error"},
		{`{"response_protocol":"openai","model_id":"model-1","messages":[{"role":"user","content":"x"}],"stream":true}`, 200, "model interrupted"},
	} {
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/chat/to-model", strings.NewReader(tc.body)))
		body := w.Body.String()
		if w.Code != tc.code || !strings.Contains(body, `"error"`) || !strings.Contains(body, tc.want) || strings.Contains(body, `"finish_reason":"stop"`) {
			t.Errorf("response %d: %s, want %d %q", w.Code, body, tc.code, tc.want)
		}
	}
}

func TestChatToModelRejectsEmptyStream(t *testing.T) {
	engine := setupModelChat(t, entity.ModelTypeChat, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: [DONE]\n\n")
	})
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/chat/to-model", strings.NewReader(
		`{"response_protocol":"openai","model_id":"model-1","messages":[{"role":"user","content":"test"}],"stream":true}`)))
	if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "empty model stream") {
		t.Fatalf("empty stream: %d %s", w.Code, w.Body)
	}
}

func TestChatToModelNativeContract(t *testing.T) {
	engine := setupModelChat(t, entity.ModelTypeChat, func(w http.ResponseWriter, r *http.Request) {
		var req openAIModelRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if req.Stream {
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"why\",\"content\":\"answer\"}}]}\n\ndata: [DONE]\n\n")
			return
		}
		if len(req.Messages) != 2 || req.Messages[0].Role != "system" {
			t.Errorf("lost native history: %v", req.Messages)
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"answer"}}]}`)
	})
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/chat/to-model", strings.NewReader(`{"model_id":"model-1","messages":[{"role":"system","content":"rules"},{"role":"user","content":"x"}]}`)))
	if body := decodeProviderHandlerResponse(t, w); body["code"] != float64(0) || body["answer"] != "answer" || body["choices"] != nil {
		t.Fatalf("native completion: %s", w.Body)
	}
	w = httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/chat/to-model", strings.NewReader(`{"model_id":"model-1","stream":true,"question":"x"}`)))
	for _, marker := range []string{"[REASONING]why", "[MESSAGE]answer", "[DONE]"} {
		if !strings.Contains(w.Body.String(), marker) {
			t.Fatalf("native stream missing %q: %s", marker, w.Body)
		}
	}
}
