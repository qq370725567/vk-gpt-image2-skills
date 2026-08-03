package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"image/png"
	"io"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/disintegration/imaging"
)

//go:embed painter.html
var painterHTML string

var errPainterCancelled = errors.New("manual mask drawing was cancelled")

type maskPainterOptions struct {
	Image          string
	Output         string
	Overlay        string
	MaxDisplaySide int
	BrushSize      int
	Feather        float64
	NoOpen         bool
}

type painterPageData struct {
	Width, Height, DisplayWidth, DisplayHeight, BrushSize int
}

func parseMaskPainterOptions(args []string, output io.Writer) (maskPainterOptions, error) {
	values := maskPainterOptions{MaxDisplaySide: 1200, BrushSize: 48}
	set := flag.NewFlagSet("mask-painter", flag.ContinueOnError)
	set.SetOutput(output)
	set.StringVar(&values.Image, "image", "", "source image")
	set.StringVar(&values.Output, "output", "", "output PNG mask")
	set.StringVar(&values.Overlay, "overlay", "", "optional red overlay preview")
	set.IntVar(&values.MaxDisplaySide, "max-display-side", 1200, "maximum browser display side")
	set.IntVar(&values.BrushSize, "brush-size", 48, "initial brush size")
	set.Float64Var(&values.Feather, "feather", 0, "mask feather radius")
	set.BoolVar(&values.NoOpen, "no-open", false, "print URL without opening browser")
	if err := set.Parse(args); err != nil {
		return values, err
	}
	if values.Image == "" || values.Output == "" {
		return values, fmt.Errorf("--image and --output are required")
	}
	if values.MaxDisplaySide <= 0 || values.BrushSize <= 0 || values.Feather < 0 {
		return values, fmt.Errorf("display side and brush size must be positive; feather must be >= 0")
	}
	var err error
	values.Image, err = filepath.Abs(values.Image)
	if err != nil {
		return values, err
	}
	values.Output, err = filepath.Abs(values.Output)
	if err != nil {
		return values, err
	}
	if values.Overlay != "" {
		values.Overlay, err = filepath.Abs(values.Overlay)
	}
	return values, err
}

func runMaskPainterCommand(args []string, stdout, stderr io.Writer) int {
	values, err := parseMaskPainterOptions(args, stderr)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := runMaskPainter(values, stdout); err != nil {
		if errors.Is(err, errPainterCancelled) {
			return 2
		}
		fmt.Fprintf(stderr, "Mask painter error: %v\n", err)
		return 1
	}
	return 0
}

func openBrowser(url string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		command = exec.Command("open", url)
	default:
		command = exec.Command("xdg-open", url)
	}
	return command.Start()
}

func runMaskPainter(values maskPainterOptions, stdout io.Writer) error {
	if err := validateImageFile(values.Image, "Source image"); err != nil {
		return err
	}
	source, err := imaging.Open(values.Image, imaging.AutoOrientation(true))
	if err != nil {
		return err
	}
	width, height := source.Bounds().Dx(), source.Bounds().Dy()
	scale := min(1.0, float64(values.MaxDisplaySide)/float64(max(width, height)))
	pageData := painterPageData{
		Width: width, Height: height, DisplayWidth: max(1, int(float64(width)*scale+0.5)),
		DisplayHeight: max(1, int(float64(height)*scale+0.5)), BrushSize: values.BrushSize,
	}
	pageTemplate, err := template.New("painter").Parse(painterHTML)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()

	result := make(chan error, 1)
	var once sync.Once
	finish := func(err error) { once.Do(func() { result <- err }) }
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(response http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/" {
			http.NotFound(response, request)
			return
		}
		response.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = pageTemplate.Execute(response, pageData)
	})
	mux.HandleFunc("/image", func(response http.ResponseWriter, request *http.Request) {
		http.ServeFile(response, request, values.Image)
	})
	mux.HandleFunc("/cancel", func(response http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			http.Error(response, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		_, _ = io.WriteString(response, "cancelled")
		finish(errPainterCancelled)
	})
	mux.HandleFunc("/save", func(response http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			http.Error(response, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		request.Body = http.MaxBytesReader(response, request.Body, 128<<20)
		var payload struct {
			PNG string `json:"png"`
		}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			http.Error(response, err.Error(), http.StatusBadRequest)
			return
		}
		const prefix = "data:image/png;base64,"
		if !strings.HasPrefix(payload.PNG, prefix) {
			http.Error(response, "invalid PNG payload", http.StatusBadRequest)
			return
		}
		raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(payload.PNG, prefix))
		if err != nil {
			http.Error(response, err.Error(), http.StatusBadRequest)
			return
		}
		decoded, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			http.Error(response, err.Error(), http.StatusBadRequest)
			return
		}
		mask := imaging.Clone(decoded)
		if mask.Bounds().Dx() != width || mask.Bounds().Dy() != height {
			mask = imaging.Resize(mask, width, height, imaging.Lanczos)
		}
		alpha := make([]uint8, width*height)
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				alpha[y*width+x] = mask.NRGBAAt(x, y).A
			}
		}
		if err := saveAlphaMask(alpha, dimensions{Width: width, Height: height}, values.Output, false, values.Feather); err != nil {
			http.Error(response, err.Error(), http.StatusInternalServerError)
			return
		}
		if values.Overlay != "" {
			if err := createMaskOverlay(values.Image, values.Output, values.Overlay); err != nil {
				http.Error(response, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		_, _ = io.WriteString(response, "saved")
		finish(nil)
	})

	server := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			finish(err)
		}
	}()
	url := "http://" + listener.Addr().String() + "/"
	fmt.Fprintf(stdout, "Mask painter opened at: %s\n", url)
	if !values.NoOpen {
		if err := openBrowser(url); err != nil {
			fmt.Fprintf(stdout, "Open this URL manually: %s (%v)\n", url, err)
		}
	}
	err = <-result
	shutdownContext, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownContext)
	if err == nil {
		fmt.Fprintf(stdout, "Mask saved to: %s\n", values.Output)
		if values.Overlay != "" {
			fmt.Fprintf(stdout, "Overlay saved to: %s\n", values.Overlay)
		}
	}
	return err
}
