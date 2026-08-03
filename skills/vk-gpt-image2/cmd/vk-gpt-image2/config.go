package main

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	apiHostSetting   = "API_HOST"
	apiKeySetting    = "API_KEY"
	outputDirSetting = "OUTPUT_DIR"
)

var dotenvKeyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type apiConfiguration struct {
	Host      string
	Key       string
	OutputDir string
	Source    string
}

func userEnvPathFromHome(homeDir string) (string, error) {
	if strings.TrimSpace(homeDir) == "" {
		return "", fmt.Errorf("user home directory is empty")
	}
	return filepath.Clean(filepath.Join(homeDir, ".vk-gpt-image2-skills", ".env")), nil
}

func userEnvPath() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home directory: %w", err)
	}
	return userEnvPathFromHome(homeDir)
}

func parseDotenv(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	values := make(map[string]string)
	scanner := bufio.NewScanner(file)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		key, rawValue, found := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !found || !dotenvKeyPattern.MatchString(key) {
			return nil, fmt.Errorf("invalid .env entry at %s:%d", path, lineNumber)
		}
		value, err := parseDotenvValue(strings.TrimSpace(rawValue))
		if err != nil {
			return nil, fmt.Errorf("invalid value at %s:%d: %w", path, lineNumber, err)
		}
		values[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return values, nil
}

func parseDotenvValue(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if value[0] != '\'' && value[0] != '"' {
		if index := strings.Index(value, " #"); index >= 0 {
			value = value[:index]
		}
		return strings.TrimSpace(value), nil
	}
	quote := value[0]
	closing := -1
	escaped := false
	for index := 1; index < len(value); index++ {
		if quote == '"' && value[index] == '\\' && !escaped {
			escaped = true
			continue
		}
		if value[index] == quote && !escaped {
			closing = index
			break
		}
		escaped = false
	}
	if closing < 0 {
		return "", fmt.Errorf("unterminated quoted value")
	}
	remainder := strings.TrimSpace(value[closing+1:])
	if remainder != "" && !strings.HasPrefix(remainder, "#") {
		return "", fmt.Errorf("unexpected text after quoted value")
	}
	result := value[1:closing]
	if quote == '"' {
		var builder strings.Builder
		for index := 0; index < len(result); index++ {
			if result[index] != '\\' || index+1 >= len(result) {
				builder.WriteByte(result[index])
				continue
			}
			index++
			switch result[index] {
			case 'n':
				builder.WriteByte('\n')
			case 'r':
				builder.WriteByte('\r')
			case 't':
				builder.WriteByte('\t')
			case '\\', '"':
				builder.WriteByte(result[index])
			default:
				builder.WriteByte('\\')
				builder.WriteByte(result[index])
			}
		}
		result = builder.String()
	}
	return result, nil
}

func normalizeAPIHost(value string) (string, error) {
	host := strings.TrimRight(strings.TrimSpace(value), "/")
	parsed, err := url.Parse(host)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("API_HOST must be an absolute http(s) URL without a query or fragment, for example https://api.openai.com")
	}
	apiPath := strings.TrimRight(parsed.Path, "/")
	if !strings.HasSuffix(apiPath, "/v1") {
		apiPath += "/v1"
	}
	parsed.Path = apiPath
	parsed.RawPath = ""
	return parsed.String(), nil
}

func resolveConfiguredOutputDir(envPath, value string) (string, error) {
	directory := strings.TrimSpace(value)
	if directory == "" {
		directory = filepath.Dir(envPath)
	} else if !filepath.IsAbs(directory) {
		directory = filepath.Join(filepath.Dir(envPath), directory)
	}
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", outputDirSetting, err)
	}
	return filepath.Clean(absolute), nil
}

func existingConfiguredOutputDir(path string) (string, error) {
	values, err := parseDotenv(path)
	if err != nil {
		if os.IsNotExist(err) {
			return resolveConfiguredOutputDir(path, "")
		}
		return "", err
	}
	return resolveConfiguredOutputDir(path, values[outputDirSetting])
}

func loadAPIConfiguration(path string) (apiConfiguration, error) {
	info, err := os.Stat(path)
	if err != nil {
		return apiConfiguration{}, fmt.Errorf("required configuration file not found: %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return apiConfiguration{}, fmt.Errorf("required configuration path is not a regular file: %s", path)
	}
	values, err := parseDotenv(path)
	if err != nil {
		return apiConfiguration{}, err
	}
	missing := make([]string, 0, 2)
	for _, name := range []string{apiHostSetting, apiKeySetting} {
		if strings.TrimSpace(values[name]) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return apiConfiguration{}, fmt.Errorf("missing required setting(s) %s in %s", strings.Join(missing, ", "), path)
	}
	host, err := normalizeAPIHost(values[apiHostSetting])
	if err != nil {
		return apiConfiguration{}, err
	}
	outputDir, err := resolveConfiguredOutputDir(path, values[outputDirSetting])
	if err != nil {
		return apiConfiguration{}, err
	}
	return apiConfiguration{Host: host, Key: strings.TrimSpace(values[apiKeySetting]), OutputDir: outputDir, Source: path}, nil
}
