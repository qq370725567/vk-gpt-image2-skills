package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type runSummary struct {
	Mode            string           `json:"mode"`
	Endpoint        string           `json:"endpoint"`
	Model           string           `json:"model"`
	Prompt          string           `json:"prompt"`
	Size            string           `json:"size"`
	Count           int              `json:"n"`
	ResponseFormat  string           `json:"response_format"`
	Status          int              `json:"status"`
	InputImages     []string         `json:"input_images"`
	ProcessedInputs []processedInput `json:"processed_inputs"`
	Mask            *maskMetadata    `json:"mask"`
	MaskOverlay     string           `json:"mask_overlay,omitempty"`
	ResponseJSON    string           `json:"response_json"`
	OutputImages    []string         `json:"output_images"`
	TargetImages    []string         `json:"target_images"`
	RevisedPrompts  []string         `json:"revised_prompts"`
	Error           string           `json:"error,omitempty"`
}

func timestamp() string { return time.Now().Format("20060102_150405") }

func outputImagePath(directory, stem string, index, total int) string {
	if total == 1 {
		return filepath.Join(directory, stem+".png")
	}
	return filepath.Join(directory, fmt.Sprintf("%s_%d.png", stem, index))
}

func targetImagePath(directory, stem string, index, total int, target dimensions) string {
	if total == 1 {
		return filepath.Join(directory, fmt.Sprintf("%s_%s.png", stem, target.String()))
	}
	return filepath.Join(directory, fmt.Sprintf("%s_%d_%s.png", stem, index, target.String()))
}

func plannedOutputPaths(directory, stem string, count int, target *dimensions) map[string][]string {
	result := map[string][]string{"images": make([]string, count)}
	for index := range count {
		result["images"][index] = outputImagePath(directory, stem, index+1, count)
	}
	if target != nil {
		result["target_images"] = make([]string, count)
		for index := range count {
			result["target_images"][index] = targetImagePath(directory, stem, index+1, count, *target)
		}
	}
	return result
}

func responseItems(payload map[string]any) []map[string]any {
	items := make([]map[string]any, 0)
	for _, raw := range responseData(payload) {
		if item, ok := raw.(map[string]any); ok {
			items = append(items, item)
		}
	}
	return items
}

func revisedPrompts(payload map[string]any) []string {
	result := make([]string, 0)
	for _, item := range responseItems(payload) {
		if prompt, ok := item["revised_prompt"].(string); ok && prompt != "" {
			result = append(result, prompt)
		}
	}
	return result
}

func runGeneration(ctx context.Context, values options, config apiConfiguration, stdout, stderr io.Writer) int {
	if values.PromptFile != "" {
		if err := validateExistingFile(values.PromptFile, "Prompt file"); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		raw, err := os.ReadFile(values.PromptFile)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		values.Prompt = strings.TrimSpace(string(raw))
	} else {
		values.Prompt = strings.TrimSpace(values.Prompt)
	}
	if values.Prompt == "" {
		fmt.Fprintln(stderr, "prompt must not be empty")
		return 1
	}
	for _, imagePath := range values.Images {
		if err := validateImageFile(imagePath, "Input image"); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	if values.Mask != "" {
		if err := validateImageFile(values.Mask, "Mask image"); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	if err := os.MkdirAll(values.OutputDir, 0o755); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	stem := values.Basename + "_" + timestamp()
	if values.ClipboardImage {
		directory := values.ClipboardDir
		if directory == "" {
			directory = filepath.Join(values.OutputDir, "clipboard-inputs")
		}
		clipboardPath := filepath.Join(directory, stem+"_clipboard.png")
		if err := saveClipboardImage(clipboardPath); err != nil {
			fmt.Fprintf(stderr, "Failed to save clipboard image: %v\n", err)
			return 1
		}
		values.Images = append(values.Images, clipboardPath)
		fmt.Fprintf(stdout, "Clipboard image saved to: %s\n", clipboardPath)
	}
	originalImages := append([]string{}, values.Images...)
	processedImages, processedMetadata, err := preprocessInputs(values, stem)
	if err != nil {
		fmt.Fprintf(stderr, "Preprocess error: %v\n", err)
		return 1
	}
	values.Images = processedImages

	jsonPath := filepath.Join(values.OutputDir, stem+".response.json")
	summaryPath := filepath.Join(values.OutputDir, stem+".summary.json")
	mode := "generation"
	endpoint := config.Host + "/images/generations"
	if len(values.Images) > 0 {
		mode = "edit"
		endpoint = config.Host + "/images/edits"
	}
	var maskPath, maskOverlayPath string
	var metadata *maskMetadata
	if values.MaskDraw && values.DryRun {
		target, err := imageDimensions(values.Images[0])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		maskPath = filepath.Join(values.OutputDir, "generated-masks", stem+"_mask.png")
		if !values.NoMaskOverlay {
			maskOverlayPath = filepath.Join(values.OutputDir, "mask-overlays", stem+"_mask_overlay.png")
		}
		metadata = &maskMetadata{
			Mode: "draw", Path: maskPath, DrawnSource: filepath.Join(values.OutputDir, "drawn-masks", stem+"_drawn_mask.png"),
			InputSize: target.String(), Invert: values.MaskInvert, Feather: values.MaskFeather,
			Semantics: "transparent pixels are edited; red drawn areas become edit areas", Overlay: maskOverlayPath,
		}
	} else {
		drawnSource := ""
		if values.MaskDraw {
			drawnSource = filepath.Join(values.OutputDir, "drawn-masks", stem+"_drawn_mask.png")
			err := runMaskPainter(maskPainterOptions{Image: values.Images[0], Output: drawnSource, MaxDisplaySide: 1200, BrushSize: 48}, stdout)
			if err != nil {
				fmt.Fprintf(stderr, "Mask draw error: %v\n", err)
				return 1
			}
			values.Mask = drawnSource
		}
		maskPath, metadata, err = prepareMask(values, stem)
		if err != nil {
			fmt.Fprintf(stderr, "Mask error: %v\n", err)
			return 1
		}
		if maskPath != "" {
			values.Mask = maskPath
		}
		if values.MaskDraw && metadata != nil {
			metadata.Mode = "draw"
			metadata.DrawnSource = drawnSource
			metadata.Semantics = "transparent pixels are edited; red drawn areas become edit areas"
		}
		if maskPath != "" && !values.NoMaskOverlay {
			maskOverlayPath = filepath.Join(values.OutputDir, "mask-overlays", stem+"_mask_overlay.png")
			if err := createMaskOverlay(values.Images[0], maskPath, maskOverlayPath); err != nil {
				fmt.Fprintf(stderr, "Mask overlay error: %v\n", err)
				return 1
			}
			metadata.Overlay = maskOverlayPath
		}
	}

	payload := requestPayload{Model: values.Model, Prompt: values.Prompt, Size: values.Size.String(), Count: values.Count, ResponseFormat: values.ResponseFormat}
	if values.DryRun {
		fmt.Fprintln(stdout, "Dry run; no API request was sent.")
		fmt.Fprintf(stdout, "Mode: %s\nEndpoint: %s\nOutput directory: %s\nResponse path: %s\n", mode, endpoint, values.OutputDir, jsonPath)
		details := map[string]any{
			"model": payload.Model, "prompt": payload.Prompt, "size": payload.Size, "n": payload.Count,
			"response_format": payload.ResponseFormat, "image": values.Images, "original_image": originalImages,
			"processed_inputs": processedMetadata, "mask": maskPath, "mask_details": metadata,
			"summary": summaryPath, "planned_output": plannedOutputPaths(values.OutputDir, stem, values.Count, values.TargetSize),
		}
		encoded, _ := json.MarshalIndent(details, "", "  ")
		fmt.Fprintln(stdout, string(encoded))
		return 0
	}

	client := &http.Client{Timeout: values.Timeout}
	var request requestFunction
	if mode == "edit" {
		request = func(ctx context.Context) (int, map[string]any, error) {
			return requestMultipart(ctx, client, endpoint, config.Key, payload, values.Images, maskPath)
		}
	} else {
		request = func(ctx context.Context) (int, map[string]any, error) {
			return requestJSON(ctx, client, endpoint, config.Key, payload)
		}
	}
	fmt.Fprintf(stdout, "Calling OpenAI image %s API...\n", mode)
	if metadata != nil {
		fmt.Fprintf(stdout, "Mask saved to: %s\n", metadata.Path)
	}
	result, err := callWithRetries(ctx, request, jsonPath, time.Sleep)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "HTTP status: %d\nResponse saved to: %s\n", result.Status, result.ResponsePath)
	summary := runSummary{
		Mode: mode, Endpoint: endpoint, Model: payload.Model, Prompt: payload.Prompt, Size: payload.Size, Count: payload.Count,
		ResponseFormat: payload.ResponseFormat, Status: result.Status, InputImages: originalImages,
		ProcessedInputs: processedMetadata, Mask: metadata, MaskOverlay: maskOverlayPath, ResponseJSON: result.ResponsePath,
		OutputImages: []string{}, TargetImages: []string{}, RevisedPrompts: revisedPrompts(result.Payload),
	}
	if hasAPIError(result.Status, result.Payload) {
		summary.Error = errorText(responseError(result.Payload))
		_ = writeJSON(summaryPath, summary)
		fmt.Fprintf(stderr, "API error: %s\n", summary.Error)
		return 2
	}
	items := responseItems(result.Payload)
	fmt.Fprintf(stdout, "data length: %d\n", len(items))
	if len(items) == 0 {
		summary.Error = "No image data returned."
		_ = writeJSON(summaryPath, summary)
		fmt.Fprintln(stderr, summary.Error)
		return 3
	}
	for index, item := range items {
		outputPath := outputImagePath(values.OutputDir, stem, index+1, len(items))
		if err := decodeResponseImage(ctx, client, item, outputPath); err != nil {
			summary.Error = err.Error()
			_ = writeJSON(summaryPath, summary)
			fmt.Fprintln(stderr, err)
			return 3
		}
		summary.OutputImages = append(summary.OutputImages, outputPath)
		fmt.Fprintf(stdout, "Image %d saved to: %s\n", index+1, outputPath)
		if values.TargetSize != nil {
			targetPath := targetImagePath(values.OutputDir, stem, index+1, len(items), *values.TargetSize)
			if err := cropResize(outputPath, targetPath, *values.TargetSize); err != nil {
				fmt.Fprintln(stderr, err)
				return 3
			}
			summary.TargetImages = append(summary.TargetImages, targetPath)
			fmt.Fprintf(stdout, "Target image %d saved to: %s\n", index+1, targetPath)
		}
		if remote, ok := item["url"].(string); ok && remote != "" {
			fmt.Fprintf(stdout, "URL %d: %s\n", index+1, remote)
		}
		if revised, ok := item["revised_prompt"].(string); ok && revised != "" {
			fmt.Fprintf(stdout, "Revised prompt %d: %s\n", index+1, revised)
		}
	}
	if err := writeJSON(summaryPath, summary); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "Summary saved to: %s\n", summaryPath)
	return 0
}
