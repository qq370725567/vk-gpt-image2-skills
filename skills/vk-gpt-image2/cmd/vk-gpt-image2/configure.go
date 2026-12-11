package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	skill "vk-gpt-image2"
)

const (
	configurationInputLimit     = 64 * 1024
	configurationResponseLimit  = 1024 * 1024
	configurationValidationTime = 30 * time.Second
)

type configurationInput struct {
	APIHost string `json:"API_HOST"`
	APIKey  string `json:"API_KEY"`
}

type configurationReport struct {
	OK                 bool   `json:"ok"`
	Model              string `json:"model"`
	ValidationEndpoint string `json:"validation_endpoint"`
	ConfigPath         string `json:"config_path"`
}

func decodeConfigurationInput(reader io.Reader) (configurationInput, error) {
	decoder := json.NewDecoder(io.LimitReader(reader, configurationInputLimit))
	decoder.DisallowUnknownFields()
	var input configurationInput
	if err := decoder.Decode(&input); err != nil {
		return configurationInput{}, fmt.Errorf("read configuration JSON from standard input: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return configurationInput{}, fmt.Errorf("standard input must contain exactly one JSON object")
		}
		return configurationInput{}, fmt.Errorf("read configuration JSON from standard input: %w", err)
	}
	return input, nil
}

func normalizeConfigurationInput(input configurationInput) (apiConfiguration, error) {
	host, err := normalizeAPIHost(input.APIHost)
	if err != nil {
		return apiConfiguration{}, err
	}
	key := strings.TrimSpace(input.APIKey)
	if key == "" {
		return apiConfiguration{}, fmt.Errorf("API_KEY must not be empty")
	}
	if strings.ContainsAny(key, "\r\n\x00") {
		return apiConfiguration{}, fmt.Errorf("API_KEY must not contain control characters")
	}
	return apiConfiguration{Host: host, Key: key}, nil
}

func validateConfiguration(ctx context.Context, client *http.Client, config apiConfiguration, model string) (string, error) {
	single := config.Host + "/models/" + url.PathEscape(model)
	singleErr := confirmSingleModel(ctx, client, config, single, model)
	if singleErr == nil {
		return single, nil
	}
	var urlErr *url.Error
	if errors.As(singleErr, &urlErr) {
		// Network-level failure (host unreachable, timeout): the list endpoint
		// would fail identically, so stop without a second request.
		return single, singleErr
	}
	// Some gateways (commonly AI-router proxies) do not implement the
	// single-model endpoint GET /models/{model} and only support the list
	// endpoint. Fall back to GET /models and require the default model in the
	// returned model list before writing the configuration.
	list := config.Host + "/models"
	if listErr := confirmModelList(ctx, client, config, list, model); listErr == nil {
		return list, nil
	} else {
		return list, fmt.Errorf("single-model endpoint %s failed: %v; list endpoint %s failed: %v", single, singleErr, list, listErr)
	}
}

func confirmSingleModel(ctx context.Context, client *http.Client, config apiConfiguration, endpoint, model string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+config.Key)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "Codex vk-gpt-image2 skill configuration validator")
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("validation request failed: %w", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, configurationResponseLimit))
	if err != nil {
		return fmt.Errorf("read validation response: %w", err)
	}
	payload := make(map[string]any)
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fmt.Errorf("validation response was not JSON (HTTP %d)", response.StatusCode)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("validation returned HTTP %d: %s", response.StatusCode, errorText(responseError(payload)))
	}
	modelID, _ := payload["id"].(string)
	if modelID != model {
		return fmt.Errorf("validation response did not confirm model %s", model)
	}
	return nil
}

func confirmModelList(ctx context.Context, client *http.Client, config apiConfiguration, endpoint, model string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+config.Key)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "Codex vk-gpt-image2 skill configuration validator")
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("validation request failed: %w", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, configurationResponseLimit))
	if err != nil {
		return fmt.Errorf("read validation response: %w", err)
	}
	payload := make(map[string]any)
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fmt.Errorf("validation response was not JSON (HTTP %d)", response.StatusCode)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("validation returned HTTP %d: %s", response.StatusCode, errorText(responseError(payload)))
	}
	items, _ := payload["data"].([]any)
	for _, item := range items {
		entry, _ := item.(map[string]any)
		if modelID, _ := entry["id"].(string); modelID == model {
			return nil
		}
	}
	return fmt.Errorf("validation response listed no %s model (HTTP %d)", model, response.StatusCode)
}

func quoteDotenvValue(value string) string {
	replacer := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n", "\r", "\\r", "\t", "\\t")
	return "\"" + replacer.Replace(value) + "\""
}

func writeConfigurationFile(path string, config apiConfiguration) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".env.tmp-*")
	if err != nil {
		return err
	}
	temporaryPath := file.Name()
	replaced := false
	defer func() {
		_ = file.Close()
		if !replaced {
			_ = os.Remove(temporaryPath)
		}
	}()
	if err := file.Chmod(0o600); err != nil {
		return err
	}
	contents := apiHostSetting + "=" + quoteDotenvValue(config.Host) + "\n" +
		apiKeySetting + "=" + quoteDotenvValue(config.Key) + "\n" +
		outputDirSetting + "=" + quoteDotenvValue(config.OutputDir) + "\n"
	if _, err := io.WriteString(file, contents); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := replaceFile(temporaryPath, path); err != nil {
		return err
	}
	replaced = true
	return nil
}

func configureAPI(ctx context.Context, client *http.Client, path string, input configurationInput) (configurationReport, error) {
	config, err := normalizeConfigurationInput(input)
	if err != nil {
		return configurationReport{}, err
	}
	model, err := skill.DefaultModel()
	if err != nil {
		return configurationReport{}, err
	}
	endpoint, err := validateConfiguration(ctx, client, config, model)
	if err != nil {
		return configurationReport{}, err
	}
	config.OutputDir, err = existingConfiguredOutputDir(path)
	if err != nil {
		return configurationReport{}, fmt.Errorf("resolve existing %s: %w", outputDirSetting, err)
	}
	if err := writeConfigurationFile(path, config); err != nil {
		return configurationReport{}, err
	}
	return configurationReport{OK: true, Model: model, ValidationEndpoint: endpoint, ConfigPath: path}, nil
}

func runConfigureCommand(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "configure accepts JSON only through standard input; command-line API credentials are not supported")
		return 1
	}
	path, err := userEnvPath()
	if err != nil {
		fmt.Fprintf(stderr, "Configuration error: %v\n", err)
		return 1
	}
	input, err := decodeConfigurationInput(stdin)
	if err != nil {
		fmt.Fprintf(stderr, "Configuration input error: %v\n", err)
		return 1
	}
	client := &http.Client{Timeout: configurationValidationTime}
	report, err := configureAPI(context.Background(), client, path, input)
	if err != nil {
		fmt.Fprintf(stderr, "Configuration validation failed; .env was not created or changed: %v\n", err)
		return 2
	}
	_ = json.NewEncoder(stdout).Encode(report)
	return 0
}

func configurationRequiredMessage(path string) string {
	return fmt.Sprintf("Configuration required: user-level file %s was not found. Provide API_HOST and API_KEY to the AI assistant. The assistant must pass them as JSON on standard input to `vk-gpt-image2 configure`; the command validates access to the default image model and creates the user-level .env only after validation succeeds. No image request was sent.", path)
}
