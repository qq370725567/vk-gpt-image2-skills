package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	maxRetries       = 2
	emptyDataRetries = 1
)

var retryableStatuses = map[int]bool{408: true, 429: true, 500: true, 502: true, 503: true, 504: true}

type requestPayload struct {
	Model          string `json:"model"`
	Prompt         string `json:"prompt"`
	Size           string `json:"size"`
	Count          int    `json:"n"`
	ResponseFormat string `json:"response_format"`
}

type apiResult struct {
	Status       int
	Payload      map[string]any
	ResponsePath string
}

type requestFunction func(context.Context) (int, map[string]any, error)

func requestJSON(ctx context.Context, client *http.Client, endpoint, apiKey string, payload requestPayload) (int, map[string]any, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	request.Header.Set("Authorization", "Bearer "+apiKey)
	request.Header.Set("Content-Type", "application/json")
	return executeAPIRequest(client, request)
}

func requestMultipart(ctx context.Context, client *http.Client, endpoint, apiKey string, payload requestPayload, images []string, mask string) (int, map[string]any, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	fields := map[string]string{
		"model":           payload.Model,
		"prompt":          payload.Prompt,
		"size":            payload.Size,
		"n":               fmt.Sprint(payload.Count),
		"response_format": payload.ResponseFormat,
	}
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			return 0, nil, err
		}
	}
	for _, imagePath := range images {
		if err := addMultipartFile(writer, "image[]", imagePath); err != nil {
			return 0, nil, err
		}
	}
	if mask != "" {
		if err := addMultipartFile(writer, "mask", mask); err != nil {
			return 0, nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return 0, nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return 0, nil, err
	}
	request.Header.Set("Authorization", "Bearer "+apiKey)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return executeAPIRequest(client, request)
}

func addMultipartFile(writer *multipart.Writer, field, filePath string) error {
	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close()
	part, err := writer.CreateFormFile(field, filepath.Base(filePath))
	if err != nil {
		return err
	}
	_, err = io.Copy(part, file)
	return err
}

func executeAPIRequest(client *http.Client, request *http.Request) (int, map[string]any, error) {
	response, err := client.Do(request)
	if err != nil {
		return 0, nil, fmt.Errorf("request failed: %w", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return 0, nil, err
	}
	payload := make(map[string]any)
	if err := json.Unmarshal(raw, &payload); err != nil {
		return 0, nil, fmt.Errorf("response was not JSON, HTTP %d: %s", response.StatusCode, string(raw[:min(len(raw), 1000)]))
	}
	return response.StatusCode, payload, nil
}

func writeJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(path, raw, 0o644)
}

func attemptResponsePath(base string, attempt int) string {
	extension := filepath.Ext(base)
	return strings.TrimSuffix(base, extension) + fmt.Sprintf(".attempt%d", attempt) + extension
}

func callWithRetries(ctx context.Context, request requestFunction, jsonPath string, sleep func(time.Duration)) (apiResult, error) {
	maxAttempts := 1 + maxRetries
	emptyAttempts := 0
	for attempt := 1; ; attempt++ {
		status, payload, err := request(ctx)
		if err != nil {
			payload = map[string]any{"error": map[string]any{"type": "network_error", "message": err.Error()}}
			failedPath := attemptResponsePath(jsonPath, attempt)
			if writeErr := writeJSON(failedPath, payload); writeErr != nil {
				return apiResult{}, writeErr
			}
			if attempt >= maxAttempts {
				return apiResult{Status: 0, Payload: payload, ResponsePath: failedPath}, nil
			}
			sleep(time.Duration(min(1<<(attempt-1), 8)) * time.Second)
			continue
		}
		responsePath := jsonPath
		if status >= http.StatusBadRequest {
			responsePath = attemptResponsePath(jsonPath, attempt)
		}
		if err := writeJSON(responsePath, payload); err != nil {
			return apiResult{}, err
		}
		if hasAPIError(status, payload) {
			if attempt >= maxAttempts || !isRetryableResponse(status, payload) {
				return apiResult{Status: status, Payload: payload, ResponsePath: responsePath}, nil
			}
			sleep(time.Duration(min(1<<(attempt-1), 8)) * time.Second)
			continue
		}
		data := responseData(payload)
		if len(data) == 0 && emptyAttempts < emptyDataRetries {
			failedPath := attemptResponsePath(jsonPath, attempt)
			if err := writeJSON(failedPath, payload); err != nil {
				return apiResult{}, err
			}
			emptyAttempts++
			continue
		}
		if responsePath != jsonPath {
			if err := writeJSON(jsonPath, payload); err != nil {
				return apiResult{}, err
			}
			responsePath = jsonPath
		}
		return apiResult{Status: status, Payload: payload, ResponsePath: responsePath}, nil
	}
}

func responseData(payload map[string]any) []any {
	data, _ := payload["data"].([]any)
	return data
}

func responseError(payload map[string]any) map[string]any {
	errorValue, _ := payload["error"].(map[string]any)
	return errorValue
}

func hasAPIError(status int, payload map[string]any) bool {
	_, hasError := payload["error"]
	return status >= http.StatusBadRequest || hasError
}

func isRetryableResponse(status int, payload map[string]any) bool {
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return false
	}
	errorValue := responseError(payload)
	code := strings.ToLower(fmt.Sprint(errorValue["code"]))
	typeName := strings.ToLower(fmt.Sprint(errorValue["type"]))
	if strings.Contains(code, "content_policy") || strings.Contains(typeName, "content_policy") || strings.Contains(code, "insufficient_quota") || strings.Contains(typeName, "insufficient_quota") {
		return false
	}
	return retryableStatuses[status]
}

func errorText(value map[string]any) string {
	if len(value) == 0 {
		return "No structured API error was returned."
	}
	parts := make([]string, 0, 3)
	for _, key := range []string{"type", "code", "message"} {
		if text := strings.TrimSpace(fmt.Sprint(value[key])); text != "" && text != "<nil>" {
			parts = append(parts, key+"="+text)
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, "; ")
	}
	raw, _ := json.Marshal(value)
	return string(raw)
}

func decodeResponseImage(ctx context.Context, client *http.Client, item map[string]any, outputPath string) error {
	if encoded, ok := item["b64_json"].(string); ok && encoded != "" {
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return err
		}
		return os.WriteFile(outputPath, raw, 0o644)
	}
	if remote, ok := item["url"].(string); ok && remote != "" {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, remote, nil)
		if err != nil {
			return err
		}
		request.Header.Set("User-Agent", "Codex vk-gpt-image2 skill")
		response, err := client.Do(request)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return fmt.Errorf("image download failed with HTTP %d", response.StatusCode)
		}
		raw, err := io.ReadAll(response.Body)
		if err != nil {
			return err
		}
		return os.WriteFile(outputPath, raw, 0o644)
	}
	keys := make([]string, 0, len(item))
	for key := range item {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return fmt.Errorf("response item contains neither b64_json nor url; keys=%v", keys)
}
