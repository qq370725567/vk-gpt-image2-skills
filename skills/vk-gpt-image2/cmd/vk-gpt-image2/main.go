package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	skill "vk-gpt-image2"
)

var version = "dev"

const (
	defaultImageSize             = "1254x1254"
	defaultRequestTimeoutSeconds = 600
)

type stringList []string

func (values *stringList) String() string { return strings.Join(*values, ",") }
func (values *stringList) Set(value string) error {
	*values = append(*values, value)
	return nil
}

type dimensions struct {
	Width  int
	Height int
}

func (value dimensions) String() string { return fmt.Sprintf("%dx%d", value.Width, value.Height) }

type rectangle struct{ X, Y, Width, Height int }
type circle struct{ X, Y, Radius int }

func (value rectangle) MarshalJSON() ([]byte, error) {
	return json.Marshal([]int{value.X, value.Y, value.Width, value.Height})
}

func (value circle) MarshalJSON() ([]byte, error) {
	return json.Marshal([]int{value.X, value.Y, value.Radius})
}

type options struct {
	Prompt             string
	PromptFile         string
	Model              string
	Images             stringList
	ClipboardImage     bool
	ClipboardDir       string
	Mask               string
	MaskDraw           bool
	MaskAuto           string
	MaskRectRaw        string
	MaskCircleRaw      string
	MaskRect           *rectangle
	MaskCircle         *circle
	MaskInvert         bool
	MaskFeather        float64
	NoPreprocess       bool
	MaxInputSide       int
	MaxInputMegapixels float64
	JPEGQuality        int
	NoMaskOverlay      bool
	SizeRaw            string
	Size               dimensions
	TargetSizeRaw      string
	TargetSize         *dimensions
	Count              int
	ResponseFormat     string
	ReportFormat       string
	OutputDir          string
	Basename           string
	Timeout            time.Duration
	DryRun             bool
	SelfTest           bool
}

func newFlagSet(output io.Writer, values *options, defaultModel string) *flag.FlagSet {
	set := flag.NewFlagSet("vk-gpt-image2", flag.ContinueOnError)
	set.SetOutput(output)
	set.StringVar(&values.Prompt, "prompt", "", "English image prompt")
	set.StringVar(&values.PromptFile, "prompt-file", "", "UTF-8 prompt file")
	set.StringVar(&values.Model, "model", defaultModel, "model name")
	set.Var(&values.Images, "image", "input/reference image; repeat for multiple images")
	set.BoolVar(&values.ClipboardImage, "clipboard-image", false, "use the current OS clipboard image")
	set.StringVar(&values.ClipboardDir, "clipboard-dir", "", "clipboard snapshot directory")
	set.StringVar(&values.Mask, "mask", "", "mask image")
	set.BoolVar(&values.MaskDraw, "mask-draw", false, "open the browser mask painter")
	set.StringVar(&values.MaskAuto, "mask-auto", "", "full|center|border|rect|circle|alpha")
	set.StringVar(&values.MaskRectRaw, "mask-rect", "", "X,Y,W,H")
	set.StringVar(&values.MaskCircleRaw, "mask-circle", "", "X,Y,R")
	set.BoolVar(&values.MaskInvert, "mask-invert", false, "invert edit and preserve areas")
	set.Float64Var(&values.MaskFeather, "mask-feather", 0, "mask feather radius")
	set.BoolVar(&values.NoPreprocess, "no-preprocess", false, "upload original images")
	set.IntVar(&values.MaxInputSide, "max-input-side", 2048, "maximum processed image side")
	set.Float64Var(&values.MaxInputMegapixels, "max-input-megapixels", 8, "maximum processed megapixels")
	set.IntVar(&values.JPEGQuality, "jpeg-quality", 92, "processed JPEG quality")
	set.BoolVar(&values.NoMaskOverlay, "no-mask-overlay", false, "skip mask overlay preview")
	set.StringVar(&values.SizeRaw, "size", defaultImageSize, "requested WIDTHxHEIGHT")
	set.StringVar(&values.TargetSizeRaw, "target-size", "", "post-process to WIDTHxHEIGHT")
	set.IntVar(&values.Count, "n", 1, "number of variants")
	set.StringVar(&values.ResponseFormat, "response-format", "b64_json", "b64_json|url")
	set.StringVar(&values.ReportFormat, "report-format", "text", "text|json")
	set.StringVar(&values.OutputDir, "output-dir", "", "output root directory; default OUTPUT_DIR or the .env directory")
	set.StringVar(&values.Basename, "basename", "image2", "output basename")
	timeoutSeconds := defaultRequestTimeoutSeconds
	set.IntVar(&timeoutSeconds, "timeout", defaultRequestTimeoutSeconds, fmt.Sprintf("request timeout in seconds (default %d)", defaultRequestTimeoutSeconds))
	set.BoolVar(&values.DryRun, "dry-run", false, "validate without sending an API request")
	set.BoolVar(&values.SelfTest, "self-test", false, "run offline checks")
	set.Bool("version", false, "print version")
	set.Usage = func() {
		fmt.Fprintf(output, "Usage: vk-gpt-image2 [options]\n\n")
		set.PrintDefaults()
	}
	set.VisitAll(func(item *flag.Flag) {
		if item.Name == "timeout" {
			item.Value = &secondsValue{target: &values.Timeout, seconds: &timeoutSeconds}
		}
	})
	return set
}

type secondsValue struct {
	target  *time.Duration
	seconds *int
}

func (value *secondsValue) String() string {
	if value == nil || value.seconds == nil {
		return strconv.Itoa(defaultRequestTimeoutSeconds)
	}
	return strconv.Itoa(*value.seconds)
}

func (value *secondsValue) Set(raw string) error {
	seconds, err := strconv.Atoi(raw)
	if err != nil {
		return err
	}
	*value.seconds = seconds
	*value.target = time.Duration(seconds) * time.Second
	return nil
}

func parseOptions(args []string, output io.Writer) (options, error) {
	values := options{Timeout: defaultRequestTimeoutSeconds * time.Second}
	defaultModel, err := skill.DefaultModel()
	if err != nil {
		return values, err
	}
	set := newFlagSet(output, &values, defaultModel)
	if err := set.Parse(args); err != nil {
		return values, err
	}
	if set.NArg() > 0 {
		return values, fmt.Errorf("unexpected arguments: %s", strings.Join(set.Args(), " "))
	}
	printVersion := false
	set.Visit(func(item *flag.Flag) {
		if item.Name == "version" {
			printVersion = true
		}
	})
	if printVersion {
		fmt.Fprintln(output, version)
		return values, errVersionPrinted
	}
	values.Size, err = parseDimensions(values.SizeRaw)
	if err != nil {
		return values, fmt.Errorf("--size: %w", err)
	}
	if values.TargetSizeRaw != "" {
		target, err := parseDimensions(values.TargetSizeRaw)
		if err != nil {
			return values, fmt.Errorf("--target-size: %w", err)
		}
		values.TargetSize = &target
	}
	if values.MaskRectRaw != "" {
		parsed, err := parseRectangle(values.MaskRectRaw)
		if err != nil {
			return values, err
		}
		values.MaskRect = &parsed
	}
	if values.MaskCircleRaw != "" {
		parsed, err := parseCircle(values.MaskCircleRaw)
		if err != nil {
			return values, err
		}
		values.MaskCircle = &parsed
	}
	if values.OutputDir != "" {
		values.OutputDir, err = filepath.Abs(values.OutputDir)
		if err != nil {
			return values, err
		}
	}
	for index, item := range values.Images {
		values.Images[index], err = filepath.Abs(item)
		if err != nil {
			return values, err
		}
	}
	for source, destination := range map[*string]*string{&values.PromptFile: &values.PromptFile, &values.ClipboardDir: &values.ClipboardDir, &values.Mask: &values.Mask} {
		if *source != "" {
			*destination, err = filepath.Abs(*source)
			if err != nil {
				return values, err
			}
		}
	}
	if err := validateOptions(values); err != nil {
		return values, err
	}
	return values, nil
}

var errVersionPrinted = errors.New("version printed")

func datedOutputDir(commandRoot, configuredRoot string, date time.Time) (string, error) {
	root := commandRoot
	if root == "" {
		root = configuredRoot
	}
	if root == "" {
		return "", fmt.Errorf("output root directory is empty")
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	year, month, day := date.Date()
	return filepath.Join(filepath.Clean(absolute), strconv.Itoa(year), strconv.Itoa(int(month)), strconv.Itoa(day)), nil
}

func parseDimensions(value string) (dimensions, error) {
	left, right, found := strings.Cut(strings.ToLower(value), "x")
	if !found {
		return dimensions{}, fmt.Errorf("must look like WIDTHxHEIGHT")
	}
	width, errWidth := strconv.Atoi(left)
	height, errHeight := strconv.Atoi(right)
	if errWidth != nil || errHeight != nil || width <= 0 || height <= 0 {
		return dimensions{}, fmt.Errorf("dimensions must be positive integers")
	}
	return dimensions{Width: width, Height: height}, nil
}

func parseIntegerList(value string, count int, label string) ([]int, error) {
	parts := strings.Split(value, ",")
	if len(parts) != count {
		return nil, fmt.Errorf("%s must contain %d comma-separated integers", label, count)
	}
	result := make([]int, count)
	for index, part := range parts {
		parsed, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return nil, fmt.Errorf("%s contains a non-integer", label)
		}
		result[index] = parsed
	}
	return result, nil
}

func parseRectangle(value string) (rectangle, error) {
	parts, err := parseIntegerList(value, 4, "--mask-rect")
	if err != nil {
		return rectangle{}, err
	}
	if parts[0] < 0 || parts[1] < 0 || parts[2] <= 0 || parts[3] <= 0 {
		return rectangle{}, fmt.Errorf("--mask-rect requires X,Y >= 0 and W,H > 0")
	}
	return rectangle{X: parts[0], Y: parts[1], Width: parts[2], Height: parts[3]}, nil
}

func parseCircle(value string) (circle, error) {
	parts, err := parseIntegerList(value, 3, "--mask-circle")
	if err != nil {
		return circle{}, err
	}
	if parts[0] < 0 || parts[1] < 0 || parts[2] <= 0 {
		return circle{}, fmt.Errorf("--mask-circle requires X,Y >= 0 and R > 0")
	}
	return circle{X: parts[0], Y: parts[1], Radius: parts[2]}, nil
}

func validateOptions(values options) error {
	if values.Prompt != "" && values.PromptFile != "" {
		return fmt.Errorf("--prompt and --prompt-file are mutually exclusive")
	}
	if !values.SelfTest && strings.TrimSpace(values.Prompt) == "" && values.PromptFile == "" {
		return fmt.Errorf("prompt is required unless --self-test is used")
	}
	if values.Count <= 0 || values.MaxInputSide <= 0 || values.MaxInputMegapixels <= 0 || values.Timeout <= 0 {
		return fmt.Errorf("numeric limits and timeout must be positive")
	}
	if values.JPEGQuality < 1 || values.JPEGQuality > 100 {
		return fmt.Errorf("--jpeg-quality must be between 1 and 100")
	}
	if values.MaskFeather < 0 {
		return fmt.Errorf("--mask-feather must be >= 0")
	}
	if values.ResponseFormat != "b64_json" && values.ResponseFormat != "url" {
		return fmt.Errorf("--response-format must be b64_json or url")
	}
	if values.ReportFormat != "text" && values.ReportFormat != "json" {
		return fmt.Errorf("--report-format must be text or json")
	}
	validMaskModes := map[string]bool{"": true, "full": true, "center": true, "border": true, "rect": true, "circle": true, "alpha": true}
	if !validMaskModes[values.MaskAuto] {
		return fmt.Errorf("invalid --mask-auto mode: %s", values.MaskAuto)
	}
	maskModes := 0
	for _, enabled := range []bool{values.Mask != "", values.MaskAuto != "", values.MaskDraw} {
		if enabled {
			maskModes++
		}
	}
	if maskModes > 1 {
		return fmt.Errorf("--mask, --mask-auto, and --mask-draw are mutually exclusive")
	}
	if maskModes > 0 && len(values.Images) == 0 && !values.ClipboardImage {
		return fmt.Errorf("mask editing requires at least one --image or --clipboard-image")
	}
	if values.MaskRect != nil && values.MaskAuto != "rect" {
		return fmt.Errorf("--mask-rect can only be used with --mask-auto rect")
	}
	if values.MaskCircle != nil && values.MaskAuto != "circle" {
		return fmt.Errorf("--mask-circle can only be used with --mask-auto circle")
	}
	return nil
}

func main() {
	os.Exit(realMain(os.Args[1:], os.Stdout, os.Stderr))
}

func realMain(args []string, stdout, stderr io.Writer) int {
	return realMainWithInput(args, os.Stdin, stdout, stderr)
}

func realMainWithInput(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "mask-painter" {
		return runMaskPainterCommand(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "configure" {
		return runConfigureCommand(args[1:], stdin, stdout, stderr)
	}
	values, err := parseOptions(args, stderr)
	if errors.Is(err, errVersionPrinted) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	envPath, err := userEnvPath()
	if err != nil {
		fmt.Fprintf(stderr, "Configuration error: %v\n", err)
		return 1
	}
	config, err := loadAPIConfiguration(envPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(stderr, configurationRequiredMessage(envPath))
			return 1
		}
		fmt.Fprintf(stderr, "Configuration error: %v\n", err)
		return 1
	}
	values.OutputDir, err = datedOutputDir(values.OutputDir, config.OutputDir, time.Now())
	if err != nil {
		fmt.Fprintf(stderr, "Output directory error: %v\n", err)
		return 1
	}
	if values.SelfTest {
		report := buildSelfTest(values, config)
		_ = json.NewEncoder(stdout).Encode(report)
		if report.OK {
			return 0
		}
		return 1
	}
	ctx := context.Background()
	return runGeneration(ctx, values, config, stdout, stderr)
}

type selfTestCheck struct {
	Name     string `json:"name"`
	OK       bool   `json:"ok"`
	Blocking bool   `json:"blocking"`
	Detail   string `json:"detail"`
}

type selfTestReport struct {
	OK      bool            `json:"ok"`
	Offline bool            `json:"offline"`
	Checks  []selfTestCheck `json:"checks"`
}

func buildSelfTest(values options, config apiConfiguration) selfTestReport {
	checks := make([]selfTestCheck, 0, 10)
	add := func(name string, ok bool, detail string, blocking bool) {
		checks = append(checks, selfTestCheck{Name: name, OK: ok, Blocking: blocking, Detail: detail})
	}
	add("runtime", true, fmt.Sprintf("%s/%s; version=%s; standalone=true", runtime.GOOS, runtime.GOARCH, version), true)
	add("user_env_file", true, config.Source, true)
	add("api_key", config.Key != "", "API key is set; source="+config.Source+":"+apiKeySetting, true)
	add("api_host", true, config.Host+"; source="+config.Source+":"+apiHostSetting, true)
	add("generations_endpoint", true, config.Host+"/images/generations", true)
	add("edits_endpoint", true, config.Host+"/images/edits", true)
	executable, err := os.Executable()
	add("executable", err == nil, executable, true)
	add("browser_mask_painter", len(painterHTML) > 0, "embedded", true)
	if err := os.MkdirAll(values.OutputDir, 0o755); err != nil {
		add("output_dir_writable", false, err.Error(), true)
	} else {
		probe := filepath.Join(values.OutputDir, ".gpt-image2-self-test")
		err := os.WriteFile(probe, []byte("ok"), 0o600)
		if err == nil {
			err = os.Remove(probe)
		}
		add("output_dir_writable", err == nil, values.OutputDir, true)
	}
	backend := clipboardBackendDescription()
	add("clipboard_backend", backend != "none", backend, false)
	ok := true
	for _, check := range checks {
		if check.Blocking && !check.OK {
			ok = false
		}
	}
	return selfTestReport{OK: ok, Offline: true, Checks: checks}
}
