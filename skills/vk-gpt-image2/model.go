package skill

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

//go:embed bin/default-model.txt
var buildModel string

// DefaultModel uses the model file beside the CLI. An executable distributed
// on its own uses the copy embedded at build time.
func DefaultModel() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	path := filepath.Join(filepath.Dir(executable), "default-model.txt")
	data, err := os.ReadFile(path)
	raw := buildModel
	if err == nil {
		raw = string(data)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	model := strings.TrimSpace(strings.TrimPrefix(raw, "\uFEFF"))
	if model == "" || strings.IndexFunc(model, unicode.IsSpace) >= 0 || strings.IndexFunc(model, unicode.IsControl) >= 0 {
		return "", fmt.Errorf("default-model.txt must contain a single model ID")
	}
	return model, nil
}
