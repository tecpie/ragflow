// Copyright 2026 The InfiniFlow Authors. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package handler

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"ragflow/internal/common"
	"ragflow/internal/entity"
	"ragflow/internal/permission"
	"ragflow/internal/permission/testsupport"
	"ragflow/internal/service"
)

func TestModelAudioTranscriptionUpload(t *testing.T) {
	t.Setenv(common.EnvAllowAnyHost, "true")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file, _, err := r.FormFile("file")
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer file.Close()
		data, err := io.ReadAll(file)
		if err != nil || string(data) != "RIFF" || r.FormValue("model") != "whisper-1" || r.FormValue("language") != "zh" {
			t.Errorf("unexpected transcription request: data=%q fields=%v err=%v", data, r.MultipartForm.Value, err)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"text":"变电站"}`)
	}))
	defer server.Close()
	db := setupProviderHandlerTestDB(t)
	useProviderHandlerTestDB(t, db)
	seedProviderHandlerModel(t, db)
	if err := testsupport.PrepareEnterprisePermissionFixture(db, "tenant-1", "user-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&entity.TenantModel{}).Where("id = ?", "model-1").Updates(map[string]any{
		"model_name": "whisper-1", "model_type": int(entity.ModelTypeSpeech2Text),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&entity.TenantModelInstance{}).Where("id = ?", "instance-1").
		Update("extra", fmt.Sprintf(`{"base_url":%q}`, server.URL)).Error; err != nil {
		t.Fatal(err)
	}
	h := NewProviderHandler(nil, nil, service.NewModelCallService())
	for _, tc := range []struct {
		filename, model string
		ok              bool
	}{
		{"sample.wav", "model-1", true},
		{"sample.wav", "", false},
		{"sample.txt", "model-1", false},
	} {
		t.Run(tc.filename+"-"+tc.model, func(t *testing.T) {
			var buf bytes.Buffer
			form := multipart.NewWriter(&buf)
			part, err := form.CreateFormFile("file", tc.filename)
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprint(part, "RIFF")
			form.WriteField("language", "zh")
			form.WriteField("model_id", tc.model)
			form.Close()
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/audio/transcriptions", &buf)
			c.Request.Header.Set("Content-Type", form.FormDataContentType())
			c.Request = c.Request.WithContext(permission.WithIdentity(c.Request.Context(), "user-1", "tenant-1"))
			h.TranscribeAudio(c)
			body := decodeProviderHandlerResponse(t, w)
			if (body["code"] == float64(0)) != tc.ok || tc.ok && body["data"].(map[string]any)["text"] != "变电站" {
				t.Fatalf("unexpected result %v", body)
			}
		})
	}
}
