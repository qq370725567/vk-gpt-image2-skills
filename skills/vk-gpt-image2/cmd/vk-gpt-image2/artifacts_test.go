package main

import (
	"bufio"
	"bytes"
	"context"
	"debug/buildinfo"
	"debug/macho"
	"debug/pe"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func assertBuildSettings(t *testing.T, path, wantOS, wantArch string) {
	t.Helper()
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	settings := make(map[string]string)
	for _, setting := range info.Settings {
		settings[setting.Key] = setting.Value
	}
	if settings["GOOS"] != wantOS || settings["GOARCH"] != wantArch || settings["CGO_ENABLED"] != "0" {
		t.Fatalf("unexpected build settings for %s: GOOS=%s GOARCH=%s CGO_ENABLED=%s", path, settings["GOOS"], settings["GOARCH"], settings["CGO_ENABLED"])
	}
}

func TestPackagedWindowsMaskPainter(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("runs the packaged Windows x64 executable on a matching host")
	}
	directory := t.TempDir()
	source := filepath.Join(directory, "source.png")
	output := filepath.Join(directory, "mask.png")
	pngPayload := writeTestPNG(t, source, 20, 16)
	executable := filepath.Join("..", "..", "bin", "vk-gpt-image2-windows-amd64.exe")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, executable, "mask-painter", "--image", source, "--output", output, "--no-open")
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(stdout)
	if !scanner.Scan() {
		t.Fatalf("painter did not print URL: %s", stderr.String())
	}
	line := scanner.Text()
	start := strings.Index(line, "http://")
	if start < 0 {
		t.Fatalf("painter URL missing: %s", line)
	}
	body, _ := json.Marshal(map[string]string{"png": "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngPayload)})
	response, err := http.Post(line[start:]+"save", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("save returned HTTP %d", response.StatusCode)
	}
	if err := command.Wait(); err != nil {
		t.Fatalf("packaged painter failed: %v; stderr=%s", err, stderr.String())
	}
	if err := validateExistingFile(output, "Mask"); err != nil {
		t.Fatal(err)
	}
}

func TestPackagedWindowsConfigurationBootstrap(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("runs the packaged Windows x64 executable on a matching host")
	}
	directory := t.TempDir()
	t.Setenv("USERPROFILE", directory)
	bin := filepath.Join(directory, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	packaged := filepath.Join("..", "..", "bin", "vk-gpt-image2-windows-amd64.exe")
	rawExecutable, err := os.ReadFile(packaged)
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(bin, "vk-gpt-image2-windows-amd64.exe")
	if err := os.WriteFile(executable, rawExecutable, 0o755); err != nil {
		t.Fatal(err)
	}

	missing := exec.Command(executable, "--prompt", "missing config", "--dry-run")
	missingOutput, err := missing.CombinedOutput()
	if err == nil || !bytes.Contains(missingOutput, []byte("Provide API_HOST and API_KEY")) {
		t.Fatalf("missing configuration guidance failed: err=%v output=%s", err, missingOutput)
	}

	const model = "test-image-upgrade"
	if err := os.WriteFile(filepath.Join(bin, "default-model.txt"), []byte(model+"\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("Content-Type", "application/json")
		if request.URL.Path != "/v1/models/"+model && request.URL.Path != "/v1/models" {
			t.Errorf("unexpected validation path: %s", request.URL.Path)
		}
		if request.Header.Get("Authorization") != "Bearer valid-key" {
			response.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(response).Encode(map[string]any{"error": map[string]any{"code": "invalid_api_key"}})
			return
		}
		if request.URL.Path != "/v1/models/"+model {
			t.Errorf("valid key unexpectedly used list validation: %s", request.URL.Path)
		}
		_ = json.NewEncoder(response).Encode(map[string]any{"id": model, "object": "model"})
	}))
	defer server.Close()

	validInput, _ := json.Marshal(configurationInput{APIHost: server.URL, APIKey: "valid-key"})
	configure := exec.Command(executable, "configure")
	configure.Stdin = bytes.NewReader(validInput)
	configureOutput, err := configure.CombinedOutput()
	if err != nil {
		t.Fatalf("packaged configure failed: %v output=%s", err, configureOutput)
	}
	for _, test := range []struct {
		args []string
		want string
	}{
		{nil, model},
		{[]string{"--model", "custom-model"}, "custom-model"},
	} {
		args := append([]string{"--dry-run", "--prompt", "model selection"}, test.args...)
		output, err := exec.Command(executable, args...).CombinedOutput()
		if err != nil || !bytes.Contains(output, []byte(`"model": "`+test.want+`"`)) {
			t.Fatalf("packaged dry run: want model %q, err=%v output=%s", test.want, err, output)
		}
	}
	envPath := filepath.Join(directory, ".vk-gpt-image2-skills", ".env")
	config, err := loadAPIConfiguration(envPath)
	if err != nil || config.Key != "valid-key" || config.Host != server.URL+"/v1" || config.OutputDir != filepath.Dir(envPath) {
		t.Fatalf("packaged configure wrote invalid .env: %#v err=%v", config, err)
	}
	configuredValues, err := parseDotenv(envPath)
	if err != nil || configuredValues[outputDirSetting] != filepath.Dir(envPath) {
		t.Fatalf("packaged configure did not write %s: values=%#v err=%v", outputDirSetting, configuredValues, err)
	}
	original, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}

	invalidInput, _ := json.Marshal(configurationInput{APIHost: server.URL, APIKey: "invalid-key"})
	configure = exec.Command(executable, "configure")
	configure.Stdin = bytes.NewReader(invalidInput)
	if output, err := configure.CombinedOutput(); err == nil {
		t.Fatalf("packaged configure accepted invalid key: %s", output)
	}
	afterFailure, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, afterFailure) {
		t.Fatal("packaged configure changed .env after failed validation")
	}
	if _, err := os.Stat(filepath.Join(directory, ".env")); !os.IsNotExist(err) {
		t.Fatalf("packaged configure wrote a repository-local .env: %v", err)
	}
}

func assertNoThirdPartyLibraries(t *testing.T, libraries []string) {
	t.Helper()
	for _, library := range libraries {
		lower := strings.ToLower(library)
		for _, forbidden := range []string{"libvips", "sharp", "node", "python", "mingw", "msys"} {
			if strings.Contains(lower, forbidden) {
				t.Fatalf("unexpected third-party runtime library: %s", library)
			}
		}
	}
}

func TestPackagedExecutableFormats(t *testing.T) {
	bin := filepath.Join("..", "..", "bin")
	windowsTargets := []struct {
		name    string
		machine uint16
		arch    string
	}{
		{"vk-gpt-image2-windows-amd64.exe", pe.IMAGE_FILE_MACHINE_AMD64, "amd64"},
		{"vk-gpt-image2-windows-arm64.exe", pe.IMAGE_FILE_MACHINE_ARM64, "arm64"},
	}
	for _, target := range windowsTargets {
		path := filepath.Join(bin, target.name)
		file, err := pe.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if file.FileHeader.Machine != target.machine {
			t.Errorf("%s has machine %#x", target.name, file.FileHeader.Machine)
		}
		libraries, err := file.ImportedLibraries()
		_ = file.Close()
		if err != nil {
			t.Fatal(err)
		}
		assertNoThirdPartyLibraries(t, libraries)
		assertBuildSettings(t, path, "windows", target.arch)
	}

	macOSTargets := []struct {
		name string
		cpu  macho.Cpu
		arch string
	}{
		{"vk-gpt-image2-macos-amd64", macho.CpuAmd64, "amd64"},
		{"vk-gpt-image2-macos-arm64", macho.CpuArm64, "arm64"},
	}
	for _, target := range macOSTargets {
		path := filepath.Join(bin, target.name)
		file, err := macho.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if file.Cpu != target.cpu {
			t.Errorf("%s has CPU %s", target.name, file.Cpu)
		}
		hasCodeSignature := false
		for _, load := range file.Loads {
			raw := load.Raw()
			if len(raw) >= 4 && file.ByteOrder.Uint32(raw[:4]) == 0x1d {
				hasCodeSignature = true
			}
		}
		if target.arch == "arm64" && !hasCodeSignature {
			t.Errorf("%s is missing the ad-hoc code signature required by macOS ARM64", target.name)
		}
		libraries, err := file.ImportedLibraries()
		_ = file.Close()
		if err != nil {
			t.Fatal(err)
		}
		assertNoThirdPartyLibraries(t, libraries)
		assertBuildSettings(t, path, "darwin", target.arch)
	}
}
