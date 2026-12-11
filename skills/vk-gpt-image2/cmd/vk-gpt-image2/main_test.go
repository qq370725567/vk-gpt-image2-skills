package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func writeTestPNG(t *testing.T, path string, width, height int) []byte {
	t.Helper()
	value := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			value.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 5), G: uint8(y * 7), B: 120, A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, value); err != nil {
		t.Fatal(err)
	}
	if path != "" {
		if err := os.WriteFile(path, buffer.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return buffer.Bytes()
}

func TestLoadAPIConfigurationUsesOnlySpecifiedDotenv(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, ".env")
	if err := os.WriteFile(path, []byte("API_HOST=https://example.test\nAPI_KEY=from_file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("API_HOST", "https://environment.invalid/v1")
	t.Setenv("API_KEY", "from_environment")
	config, err := loadAPIConfiguration(path)
	if err != nil {
		t.Fatal(err)
	}
	if config.Host != "https://example.test/v1" || config.Key != "from_file" || config.OutputDir != directory {
		t.Fatalf("unexpected config: %#v", config)
	}
	if _, err := loadAPIConfiguration(filepath.Join(directory, "missing.env")); err == nil {
		t.Fatal("missing .env was accepted")
	}
	if err := os.WriteFile(path, []byte("API_HOST=https://example.test/v1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAPIConfiguration(path); err == nil || !strings.Contains(err.Error(), "API_KEY") {
		t.Fatalf("missing API_KEY was accepted: %v", err)
	}
}

func TestConfiguredOutputDirectoryResolution(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, ".env")
	absoluteRoot := filepath.Join(t.TempDir(), "absolute-output")
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{name: "missing", want: directory},
		{name: "empty", value: "OUTPUT_DIR=\n", want: directory},
		{name: "relative", value: "OUTPUT_DIR=images\n", want: filepath.Join(directory, "images")},
		{name: "absolute", value: "OUTPUT_DIR=" + quoteDotenvValue(absoluteRoot) + "\n", want: absoluteRoot},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			contents := "API_HOST=https://example.test\nAPI_KEY=test\n" + test.value
			if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
				t.Fatal(err)
			}
			config, err := loadAPIConfiguration(path)
			if err != nil {
				t.Fatal(err)
			}
			if config.OutputDir != filepath.Clean(test.want) {
				t.Fatalf("output directory = %q, want %q", config.OutputDir, test.want)
			}
		})
	}
}

func TestUserEnvPathUsesPlatformHomeDirectory(t *testing.T) {
	directory := t.TempDir()
	homeVariable := "HOME"
	if runtime.GOOS == "windows" {
		homeVariable = "USERPROFILE"
	}
	t.Setenv(homeVariable, directory)

	path, err := userEnvPath()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(directory, ".vk-gpt-image2-skills", ".env")
	if path != want {
		t.Fatalf("user config path = %q, want %q", path, want)
	}
	if _, err := userEnvPathFromHome(""); err == nil {
		t.Fatal("empty home directory was accepted")
	}
}

func packagedDefaultModel(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "bin", "default-model.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(strings.TrimPrefix(string(raw), "\uFEFF"))
}

func TestConfigureWritesOnlyAfterSuccessfulValidation(t *testing.T) {
	model := packagedDefaultModel(t)
	directory := t.TempDir()
	path := filepath.Join(directory, ".env")
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		requests++
		if request.URL.Path != "/v1/models/"+model {
			t.Errorf("unexpected validation path: %s", request.URL.Path)
		}
		if request.Header.Get("Authorization") != "Bearer valid-key" {
			t.Error("validation request did not use the supplied key")
		}
		response.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(response).Encode(map[string]any{"id": model, "object": "model"})
	}))
	defer server.Close()

	report, err := configureAPI(context.Background(), server.Client(), path, configurationInput{APIHost: server.URL, APIKey: "valid-key"})
	if err != nil {
		t.Fatal(err)
	}
	if !report.OK || report.Model != model || requests != 1 {
		t.Fatalf("unexpected configuration report: %#v; requests=%d", report, requests)
	}
	config, err := loadAPIConfiguration(path)
	if err != nil {
		t.Fatal(err)
	}
	if config.Host != server.URL+"/v1" || config.Key != "valid-key" || config.OutputDir != directory {
		t.Fatalf("unexpected saved configuration: %#v", config)
	}
	values, err := parseDotenv(path)
	if err != nil {
		t.Fatal(err)
	}
	if values[outputDirSetting] != directory {
		t.Fatalf("configure wrote %s=%q, want %q", outputDirSetting, values[outputDirSetting], directory)
	}
}

func TestConfigureFallsBackToModelListWhenSingleModelEndpointUnsupported(t *testing.T) {
	model := packagedDefaultModel(t)
	directory := t.TempDir()
	path := filepath.Join(directory, ".env")
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		requests++
		response.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/v1/models/" + model:
			response.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(response).Encode(map[string]any{"error": map[string]any{"message": "not found"}})
		case "/v1/models":
			_ = json.NewEncoder(response).Encode(map[string]any{"data": []any{
				map[string]any{"id": "gpt-5.6-sol"},
				map[string]any{"id": model},
			}})
		default:
			t.Errorf("unexpected validation path: %s", request.URL.Path)
		}
	}))
	defer server.Close()

	report, err := configureAPI(context.Background(), server.Client(), path, configurationInput{APIHost: server.URL, APIKey: "valid-key"})
	if err != nil {
		t.Fatal(err)
	}
	if !report.OK || report.Model != model || requests != 2 {
		t.Fatalf("unexpected configuration report: %#v; requests=%d", report, requests)
	}
	config, err := loadAPIConfiguration(path)
	if err != nil {
		t.Fatal(err)
	}
	if config.Host != server.URL+"/v1" || config.Key != "valid-key" || config.OutputDir != directory {
		t.Fatalf("unexpected saved configuration: %#v", config)
	}
}

func TestNormalizeAPIHostAppendsVersionPath(t *testing.T) {
	tests := map[string]string{
		"https://api.openai.com":              "https://api.openai.com/v1",
		"https://api.openai.com/":             "https://api.openai.com/v1",
		"https://api.openai.com/v1":           "https://api.openai.com/v1",
		"https://api.openai.com/v1/":          "https://api.openai.com/v1",
		"https://proxy.example/openai":        "https://proxy.example/openai/v1",
		"https://proxy.example/openai/v1/":    "https://proxy.example/openai/v1",
		"http://127.0.0.1:8080/custom/api":    "http://127.0.0.1:8080/custom/api/v1",
		"http://127.0.0.1:8080/custom/api/v1": "http://127.0.0.1:8080/custom/api/v1",
	}
	for input, expected := range tests {
		actual, err := normalizeAPIHost(input)
		if err != nil {
			t.Fatalf("normalize %q: %v", input, err)
		}
		if actual != expected {
			t.Errorf("normalize %q = %q, want %q", input, actual, expected)
		}
	}
	if _, err := normalizeAPIHost("https://api.openai.com?route=test"); err == nil {
		t.Fatal("API_HOST with a query was accepted")
	}
}

func TestConfigureDoesNotWriteInvalidConfiguration(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, ".env")
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("Content-Type", "application/json")
		response.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(response).Encode(map[string]any{"error": map[string]any{"code": "invalid_api_key", "message": "invalid key"}})
	}))
	defer server.Close()

	if _, err := configureAPI(context.Background(), server.Client(), path, configurationInput{APIHost: server.URL + "/v1", APIKey: "invalid-key"}); err == nil {
		t.Fatal("invalid configuration was accepted")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf(".env was created after failed validation: %v", err)
	}
}

func TestConfigureOverwritesExistingFileAfterValidation(t *testing.T) {
	model := packagedDefaultModel(t)
	directory := t.TempDir()
	path := filepath.Join(directory, ".env")
	original := []byte("API_HOST=https://existing.test/v1\nAPI_KEY=existing\nOUTPUT_DIR=custom-images\n")
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		requests++
		response.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(response).Encode(map[string]any{"id": model, "object": "model"})
	}))
	defer server.Close()

	if _, err := configureAPI(context.Background(), server.Client(), path, configurationInput{APIHost: server.URL + "/v1", APIKey: "replacement"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	config, err := loadAPIConfiguration(path)
	if err != nil {
		t.Fatal(err)
	}
	wantOutputDir := filepath.Join(directory, "custom-images")
	if bytes.Equal(raw, original) || config.Host != server.URL+"/v1" || config.Key != "replacement" || config.OutputDir != wantOutputDir || requests != 1 {
		t.Fatalf("existing configuration was not replaced after validation: requests=%d config=%#v", requests, config)
	}
}

func TestConfigurePreservesExistingFileAfterFailedValidation(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, ".env")
	original := []byte("API_HOST=https://existing.test/v1\nAPI_KEY=existing\n")
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("Content-Type", "application/json")
		response.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(response).Encode(map[string]any{"error": map[string]any{"code": "invalid_api_key"}})
	}))
	defer server.Close()

	if _, err := configureAPI(context.Background(), server.Client(), path, configurationInput{APIHost: server.URL + "/v1", APIKey: "invalid"}); err == nil {
		t.Fatal("invalid replacement configuration was accepted")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, original) {
		t.Fatalf("failed validation changed existing configuration: %q", raw)
	}
}

func TestConfigurationInputAndMissingFileGuidance(t *testing.T) {
	input, err := decodeConfigurationInput(strings.NewReader(`{"API_HOST":"https://api.openai.com/v1","API_KEY":"secret"}`))
	if err != nil || input.APIHost != "https://api.openai.com/v1" || input.APIKey != "secret" {
		t.Fatalf("configuration input was not decoded: %#v err=%v", input, err)
	}
	if _, err := decodeConfigurationInput(strings.NewReader(`{"API_HOST":"x","API_KEY":"y","extra":true}`)); err == nil {
		t.Fatal("unknown configuration input was accepted")
	}
	message := configurationRequiredMessage("/skill/.env")
	for _, expected := range []string{"API_HOST", "API_KEY", "configure", "only after validation succeeds"} {
		if !strings.Contains(message, expected) {
			t.Fatalf("missing configuration guidance %q: %s", expected, message)
		}
	}
}

func TestParseDotenvQuotedValues(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, ".env")
	contents := "API_HOST=\"https://example.test/v1\" # comment\n" +
		"API_KEY=\"line\\nkey\\t\\\"quoted\\\"\\\\tail\\q\"\n" +
		"LITERAL='keep\\nslashes'\n"
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	values, err := parseDotenv(path)
	if err != nil {
		t.Fatal(err)
	}
	if values["API_HOST"] != "https://example.test/v1" {
		t.Fatalf("unexpected quoted host: %q", values["API_HOST"])
	}
	if values["API_KEY"] != "line\nkey\t\"quoted\"\\tail\\q" {
		t.Fatalf("unexpected escaped key: %q", values["API_KEY"])
	}
	if values["LITERAL"] != `keep\nslashes` {
		t.Fatalf("single-quoted value was modified: %q", values["LITERAL"])
	}
}

func TestMetadataJSONCompatibility(t *testing.T) {
	metadata := maskMetadata{
		Rect:   &rectangle{X: 1, Y: 2, Width: 3, Height: 4},
		Circle: &circle{X: 5, Y: 6, Radius: 7},
	}
	raw, err := json.Marshal(metadata)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	for field, expectedLength := range map[string]int{"rect": 4, "circle": 3} {
		values, ok := decoded[field].([]any)
		if !ok || len(values) != expectedLength {
			t.Fatalf("%s must be a %d-item JSON array: %s", field, expectedLength, raw)
		}
	}
}

func TestRequestTimeoutDefaultsToTenMinutes(t *testing.T) {
	values, err := parseOptions([]string{"--prompt", "timeout test"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if values.Timeout != 10*time.Minute {
		t.Fatalf("default timeout = %s, want 10m", values.Timeout)
	}

	values, err = parseOptions([]string{"--prompt", "timeout override test", "--timeout", "45"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if values.Timeout != 45*time.Second {
		t.Fatalf("explicit timeout = %s, want 45s", values.Timeout)
	}
}

func TestReportFormatOption(t *testing.T) {
	values, err := parseOptions([]string{"--prompt", "default report"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if values.ReportFormat != "text" {
		t.Fatalf("default report format = %q, want text", values.ReportFormat)
	}
	values, err = parseOptions([]string{"--prompt", "JSON report", "--report-format", "json"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if values.ReportFormat != "json" {
		t.Fatalf("explicit report format = %q, want json", values.ReportFormat)
	}
	if _, err := parseOptions([]string{"--prompt", "bad report", "--report-format", "yaml"}, io.Discard); err == nil {
		t.Fatal("unsupported report format was accepted")
	}
}

func TestOutputInspectionAndReportFormats(t *testing.T) {
	path := filepath.Join(t.TempDir(), "result.png")
	payload := writeTestPNG(t, path, 17, 13)
	output, err := inspectOutput(path)
	if err != nil {
		t.Fatal(err)
	}
	if output.FileName != "result.png" || output.Width != 17 || output.Height != 13 || output.Format != "PNG" || output.MIMEType != "image/png" || output.Bytes != int64(len(payload)) || output.SavedAt == "" {
		t.Fatalf("unexpected output metadata: %#v", output)
	}
	report := generationReport{
		Status: "success", Mode: "text-to-image", Model: "test-image-model", RequestSize: "1254x1254",
		ElapsedMS: 1234, Attempts: 2, Outputs: []outputReport{output},
	}
	var jsonOutput bytes.Buffer
	if err := writeGenerationReport(&jsonOutput, "json", report); err != nil {
		t.Fatal(err)
	}
	var decoded generationReport
	if err := json.Unmarshal(jsonOutput.Bytes(), &decoded); err != nil {
		t.Fatalf("JSON report is invalid: %v; output=%s", err, jsonOutput.String())
	}
	if decoded.Attempts != 2 || len(decoded.Outputs) != 1 || decoded.Outputs[0].Path != output.Path {
		t.Fatalf("JSON report lost data: %#v", decoded)
	}
	var textOutput bytes.Buffer
	if err := writeGenerationReport(&textOutput, "text", report); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(textOutput.String(), "Image 1 saved to: "+output.Path) {
		t.Fatalf("text report lost compatibility path: %s", textOutput.String())
	}
}

func TestDatedOutputDirUsesConfiguredRootAndCommandOverride(t *testing.T) {
	configuredRoot := filepath.Join(t.TempDir(), "configured")
	commandRoot := filepath.Join(t.TempDir(), "command")
	date := time.Date(2026, time.August, 3, 23, 59, 0, 0, time.FixedZone("test", 8*60*60))

	configured, err := datedOutputDir("", configuredRoot, date)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(configuredRoot, "2026", "8", "3"); configured != want {
		t.Fatalf("configured output directory = %q, want %q", configured, want)
	}

	overridden, err := datedOutputDir(commandRoot, configuredRoot, date)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(commandRoot, "2026", "8", "3"); overridden != want {
		t.Fatalf("command output directory = %q, want %q", overridden, want)
	}
	if _, err := datedOutputDir("", "", date); err == nil {
		t.Fatal("empty output roots were accepted")
	}
}

func TestDryRunAndSelfTestUseDatedConfiguredDirectory(t *testing.T) {
	homeDir := t.TempDir()
	homeVariable := "HOME"
	if runtime.GOOS == "windows" {
		homeVariable = "USERPROFILE"
	}
	t.Setenv(homeVariable, homeDir)
	envPath := filepath.Join(homeDir, ".vk-gpt-image2-skills", ".env")
	if err := os.MkdirAll(filepath.Dir(envPath), 0o755); err != nil {
		t.Fatal(err)
	}
	outputRoot := filepath.Join(homeDir, "configured-output")
	contents := "API_HOST=https://example.test/v1\nAPI_KEY=test\nOUTPUT_DIR=" + quoteDotenvValue(outputRoot) + "\n"
	if err := os.WriteFile(envPath, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	started := time.Now()
	var dryRunOutput, dryRunError bytes.Buffer
	if code := realMainWithInput([]string{"--prompt", "dry run", "--dry-run"}, strings.NewReader(""), &dryRunOutput, &dryRunError); code != 0 {
		t.Fatalf("dry run exited %d: %s", code, dryRunError.String())
	}
	finished := time.Now()
	candidates := make(map[string]bool)
	for _, instant := range []time.Time{started, finished} {
		path, err := datedOutputDir("", outputRoot, instant)
		if err != nil {
			t.Fatal(err)
		}
		candidates[path] = true
	}
	var datedDirectory string
	for candidate := range candidates {
		if strings.Contains(dryRunOutput.String(), "Output directory: "+candidate) {
			datedDirectory = candidate
			break
		}
	}
	if datedDirectory == "" {
		t.Fatalf("dry run did not report a dated configured directory: %s", dryRunOutput.String())
	}

	selfTestStarted := time.Now()
	var selfTestOutput, selfTestError bytes.Buffer
	if code := realMainWithInput([]string{"--self-test"}, strings.NewReader(""), &selfTestOutput, &selfTestError); code != 0 {
		t.Fatalf("self-test exited %d: %s", code, selfTestError.String())
	}
	for _, instant := range []time.Time{selfTestStarted, time.Now()} {
		path, err := datedOutputDir("", outputRoot, instant)
		if err != nil {
			t.Fatal(err)
		}
		candidates[path] = true
	}
	var report selfTestReport
	if err := json.Unmarshal(selfTestOutput.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	foundWritableCheck := false
	for _, check := range report.Checks {
		if check.Name == "output_dir_writable" && check.OK && candidates[check.Detail] {
			foundWritableCheck = true
		}
	}
	if !foundWritableCheck {
		t.Fatalf("self-test did not check a dated configured directory: %#v", report.Checks)
	}
	if info, err := os.Stat(datedDirectory); err != nil || !info.IsDir() {
		t.Fatalf("dated output directory was not created: %v", err)
	}
}

func TestImageSizeOption(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "default", args: []string{"--prompt", "default size"}, want: "1254x1254"},
		{name: "explicit", args: []string{"--prompt", "explicit size", "--size", "1024x1536"}, want: "1024x1536"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			values, err := parseOptions(test.args, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			if values.SizeRaw != test.want || values.Size.String() != test.want {
				t.Fatalf("size = %q (%s), want %q", values.SizeRaw, values.Size, test.want)
			}
		})
	}
}

func TestAutoMaskAndFeather(t *testing.T) {
	size := dimensions{Width: 32, Height: 24}
	alpha, err := autoAlphaMask("rect", size, "", &rectangle{X: 8, Y: 6, Width: 12, Height: 10}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if alpha[7*size.Width+9] != 0 || alpha[1*size.Width+1] != 255 {
		t.Fatal("rectangle alpha semantics are incorrect")
	}
	output := filepath.Join(t.TempDir(), "mask.png")
	if err := saveAlphaMask(alpha, size, output, false, 1.5); err != nil {
		t.Fatal(err)
	}
	decoded, err := imagingOpenNRGBA(output)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dx() != size.Width || decoded.Bounds().Dy() != size.Height {
		t.Fatal("wrong mask dimensions")
	}
}

func imagingOpenNRGBA(path string) (*image.NRGBA, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	decoded, _, err := image.Decode(file)
	if err != nil {
		return nil, err
	}
	result := image.NewNRGBA(decoded.Bounds())
	for y := decoded.Bounds().Min.Y; y < decoded.Bounds().Max.Y; y++ {
		for x := decoded.Bounds().Min.X; x < decoded.Bounds().Max.X; x++ {
			result.Set(x, y, decoded.At(x, y))
		}
	}
	return result, nil
}

func TestRetryPolicy(t *testing.T) {
	calls := 0
	result, err := callWithRetries(context.Background(), func(context.Context) (int, map[string]any, error) {
		calls++
		if calls == 1 {
			return 200, map[string]any{"data": []any{}}, nil
		}
		return 200, map[string]any{"data": []any{map[string]any{"b64_json": "x"}}}, nil
	}, func(time.Duration) {})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || result.Status != 200 || result.Attempts != 2 {
		t.Fatalf("empty response was not retried: calls=%d result=%#v", calls, result)
	}
	deniedCalls := 0
	denied, err := callWithRetries(context.Background(), func(context.Context) (int, map[string]any, error) {
		deniedCalls++
		return 401, map[string]any{"error": map[string]any{"code": "invalid_api_key"}}, nil
	}, func(time.Duration) {})
	if err != nil || deniedCalls != 1 || denied.Status != 401 || denied.Attempts != 1 {
		t.Fatalf("401 retry policy failed: calls=%d result=%#v err=%v", deniedCalls, denied, err)
	}
}

func assertOnlyImageArtifacts(t *testing.T, directory string) {
	t.Helper()
	err := filepath.WalkDir(directory, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.ToLower(filepath.Ext(path)) != ".png" {
			t.Errorf("unexpected non-image artifact: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(directory, "processed-inputs")); !os.IsNotExist(err) {
		t.Fatalf("processed-inputs should not remain in output directory: %v", err)
	}
}

func TestGenerationAndEditWorkflows(t *testing.T) {
	model := packagedDefaultModel(t)
	const editModel = "custom-edit-model"
	resultPNG := writeTestPNG(t, "", 40, 30)
	mode := "generation"
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("missing authorization")
		}
		if mode == "generation" {
			if request.URL.Path != "/v1/images/generations" || !strings.HasPrefix(request.Header.Get("Content-Type"), "application/json") {
				t.Errorf("bad generation request: %s %s", request.URL.Path, request.Header.Get("Content-Type"))
			}
			var payload requestPayload
			if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
				t.Error(err)
			} else if payload.Model != model {
				t.Errorf("unexpected generation model: %q", payload.Model)
			}
		} else {
			if request.URL.Path != "/v1/images/edits" {
				t.Errorf("bad edit endpoint: %s", request.URL.Path)
			}
			if err := request.ParseMultipartForm(1 << 20); err != nil {
				t.Error(err)
			} else {
				if got := request.PostFormValue("model"); got != editModel {
					t.Errorf("unexpected edit model: %q", got)
				}
				if files := request.MultipartForm.File; len(files["image[]"]) == 0 || len(files["mask"]) == 0 {
					t.Errorf("multipart files incomplete: %#v", files)
				}
			}
		}
		response.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(response).Encode(map[string]any{"data": []any{map[string]any{
			"b64_json": base64.StdEncoding.EncodeToString(resultPNG), "revised_prompt": "must stay hidden", "url": "http://172.19.57.1/private.png",
		}}})
	}))
	defer server.Close()
	config := apiConfiguration{Host: server.URL + "/v1", Key: "test-key", Source: "test"}

	generationRoot := filepath.Join(t.TempDir(), "generation")
	values, err := parseOptions([]string{"--prompt", "mock generation", "--target-size", "20x20", "--report-format", "json", "--output-dir", generationRoot}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	values.OutputDir, err = datedOutputDir(values.OutputDir, config.OutputDir, time.Date(2026, time.August, 3, 0, 0, 0, 0, time.Local))
	if err != nil {
		t.Fatal(err)
	}
	generationDir := filepath.Join(generationRoot, "2026", "8", "3")
	var generationOutput, generationError bytes.Buffer
	if code := runGeneration(context.Background(), values, config, &generationOutput, &generationError); code != 0 {
		t.Fatalf("generation exited %d: %s", code, generationError.String())
	}
	if generationError.Len() != 0 {
		t.Fatalf("successful generation wrote stderr: %s", generationError.String())
	}
	var generationReport generationReport
	if err := json.Unmarshal(generationOutput.Bytes(), &generationReport); err != nil {
		t.Fatalf("generation report is not one JSON object: %v; output=%s", err, generationOutput.String())
	}
	if generationReport.Model != model || generationReport.Mode != "text-to-image" || generationReport.Attempts != 1 || len(generationReport.Outputs) != 1 || generationReport.Outputs[0].Width != 20 || generationReport.Outputs[0].Height != 20 {
		t.Fatalf("unexpected generation report: %#v", generationReport)
	}
	if strings.Contains(generationOutput.String(), "172.19.57.1") || strings.Contains(generationOutput.String(), "must stay hidden") {
		t.Fatalf("JSON report exposed API-only fields: %s", generationOutput.String())
	}
	if matches, _ := filepath.Glob(filepath.Join(generationDir, "*_20x20.png")); len(matches) != 1 {
		t.Fatalf("target output missing: %v", matches)
	}
	assertOnlyImageArtifacts(t, generationDir)

	mode = "edit"
	editRoot := t.TempDir()
	source := filepath.Join(editRoot, "source.png")
	writeTestPNG(t, source, 32, 24)
	processedRoot := filepath.Join(editRoot, "temporary-inputs")
	if err := os.MkdirAll(processedRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, processedRoot)
	}
	editOutputRoot := filepath.Join(editRoot, "edit")
	values, err = parseOptions([]string{"--prompt", "mock edit", "--model", editModel, "--image", source, "--mask-auto", "center", "--output-dir", editOutputRoot}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	values.OutputDir, err = datedOutputDir(values.OutputDir, config.OutputDir, time.Date(2026, time.August, 3, 0, 0, 0, 0, time.Local))
	if err != nil {
		t.Fatal(err)
	}
	editDir := filepath.Join(editOutputRoot, "2026", "8", "3")
	var editOutput, editError bytes.Buffer
	if code := runGeneration(context.Background(), values, config, &editOutput, &editError); code != 0 {
		t.Fatalf("edit exited %d: %s", code, editError.String())
	}
	if editError.Len() != 0 {
		t.Fatalf("successful edit wrote stderr: %s", editError.String())
	}
	if !strings.Contains(editOutput.String(), "Model: "+editModel+"\n") {
		t.Fatalf("edit report missing requested model: %s", editOutput.String())
	}
	if !strings.Contains(editOutput.String(), "Mode: masked-edit") || !strings.Contains(editOutput.String(), "Image 1 saved to:") || strings.Contains(editOutput.String(), "172.19.57.1") || strings.Contains(editOutput.String(), "must stay hidden") {
		t.Fatalf("unexpected text report: %s", editOutput.String())
	}
	if matches, _ := filepath.Glob(filepath.Join(editDir, "image2_*.png")); len(matches) != 1 {
		t.Fatalf("edited output missing: %v", matches)
	}
	assertOnlyImageArtifacts(t, editDir)
	if entries, err := os.ReadDir(processedRoot); err != nil || len(entries) != 0 {
		t.Fatalf("temporary processed inputs were not cleaned up: entries=%v err=%v", entries, err)
	}
}

func TestJSONReportIncludesMultipleOutputs(t *testing.T) {
	first := writeTestPNG(t, "", 12, 10)
	second := writeTestPNG(t, "", 9, 7)
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(response).Encode(map[string]any{"data": []any{
			map[string]any{"b64_json": base64.StdEncoding.EncodeToString(first)},
			map[string]any{"b64_json": base64.StdEncoding.EncodeToString(second)},
		}})
	}))
	defer server.Close()
	values, err := parseOptions([]string{"--prompt", "two images", "--n", "2", "--report-format", "json", "--output-dir", t.TempDir()}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	config := apiConfiguration{Host: server.URL, Key: "test-key"}
	var stdout, stderr bytes.Buffer
	if code := runGeneration(context.Background(), values, config, &stdout, &stderr); code != 0 {
		t.Fatalf("multi-image generation exited %d: %s", code, stderr.String())
	}
	var report generationReport
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("multi-image report is invalid: %v; output=%s", err, stdout.String())
	}
	if len(report.Outputs) != 2 || report.Outputs[0].Width != 12 || report.Outputs[0].Height != 10 || report.Outputs[1].Width != 9 || report.Outputs[1].Height != 7 {
		t.Fatalf("multi-image metadata is incomplete: %#v", report.Outputs)
	}
}

func TestMaskPainterHTTP(t *testing.T) {
	directory := t.TempDir()
	source := filepath.Join(directory, "source.png")
	output := filepath.Join(directory, "mask.png")
	writeTestPNG(t, source, 20, 16)
	reader, writer := io.Pipe()
	result := make(chan error, 1)
	go func() {
		result <- runMaskPainter(maskPainterOptions{Image: source, Output: output, MaxDisplaySide: 1200, BrushSize: 48, NoOpen: true}, writer)
		_ = writer.Close()
	}()
	buffered := bufio.NewReader(reader)
	line, err := buffered.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = io.Copy(io.Discard, buffered) }()
	start := strings.Index(line, "http://")
	if start < 0 {
		t.Fatalf("painter URL missing: %q", line)
	}
	url := strings.TrimSpace(line[start:])
	mask := image.NewNRGBA(image.Rect(0, 0, 20, 16))
	for index := range mask.Pix {
		mask.Pix[index] = 255
	}
	var encoded bytes.Buffer
	_ = png.Encode(&encoded, mask)
	payload, _ := json.Marshal(map[string]string{"png": "data:image/png;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes())})
	response, err := http.Post(url+"save", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != 200 {
		t.Fatalf("save returned %d", response.StatusCode)
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if err := validateExistingFile(output, "Mask"); err != nil {
		t.Fatal(err)
	}
}
