package main

import (
	"encoding/json"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type outputReport struct {
	FileName string `json:"file_name"`
	Path     string `json:"path"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Format   string `json:"format"`
	MIMEType string `json:"mime_type"`
	Bytes    int64  `json:"bytes"`
	SavedAt  string `json:"saved_at"`
}

type generationReport struct {
	Status      string         `json:"status"`
	Mode        string         `json:"mode"`
	Model       string         `json:"model"`
	RequestSize string         `json:"request_size"`
	ElapsedMS   int64          `json:"elapsed_ms"`
	Attempts    int            `json:"attempts"`
	Outputs     []outputReport `json:"outputs"`
}

var imageMIMETypes = map[string]string{
	"bmp": "image/bmp", "gif": "image/gif", "jpeg": "image/jpeg", "png": "image/png",
	"tiff": "image/tiff", "webp": "image/webp",
}

func inspectOutput(path string) (outputReport, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return outputReport{}, err
	}
	if err := validateExistingFile(absolute, "Output image"); err != nil {
		return outputReport{}, err
	}
	file, err := os.Open(absolute)
	if err != nil {
		return outputReport{}, err
	}
	config, format, decodeErr := image.DecodeConfig(file)
	closeErr := file.Close()
	if decodeErr != nil {
		return outputReport{}, fmt.Errorf("inspect output image %s: %w", absolute, decodeErr)
	}
	if closeErr != nil {
		return outputReport{}, closeErr
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return outputReport{}, err
	}
	format = strings.ToLower(format)
	mimeType := imageMIMETypes[format]
	if mimeType == "" {
		return outputReport{}, fmt.Errorf("unsupported output image format %q: %s", format, absolute)
	}
	return outputReport{
		FileName: filepath.Base(absolute), Path: absolute, Width: config.Width, Height: config.Height,
		Format: strings.ToUpper(format), MIMEType: mimeType, Bytes: info.Size(), SavedAt: info.ModTime().Format(time.RFC3339Nano),
	}, nil
}

func buildGenerationReport(mode string, values options, attempts int, paths []string) (generationReport, error) {
	outputs := make([]outputReport, 0, len(paths))
	for _, path := range paths {
		output, err := inspectOutput(path)
		if err != nil {
			return generationReport{}, err
		}
		outputs = append(outputs, output)
	}
	return generationReport{
		Status: "success", Mode: mode, Model: values.Model, RequestSize: values.Size.String(),
		Attempts: attempts, Outputs: outputs,
	}, nil
}

func writeGenerationReport(writer io.Writer, format string, report generationReport) error {
	if format == "json" {
		encoder := json.NewEncoder(writer)
		encoder.SetEscapeHTML(false)
		return encoder.Encode(report)
	}
	fmt.Fprintln(writer, "Status: success")
	fmt.Fprintf(writer, "Mode: %s\n", report.Mode)
	fmt.Fprintf(writer, "Model: %s\n", report.Model)
	fmt.Fprintf(writer, "Request size: %s\n", report.RequestSize)
	fmt.Fprintf(writer, "Elapsed ms: %d\n", report.ElapsedMS)
	fmt.Fprintf(writer, "Attempts: %d\n", report.Attempts)
	for index, output := range report.Outputs {
		fmt.Fprintf(writer, "Image %d saved to: %s\n", index+1, output.Path)
	}
	return nil
}
