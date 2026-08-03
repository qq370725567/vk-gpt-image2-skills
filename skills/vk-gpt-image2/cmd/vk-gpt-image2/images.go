package main

import (
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/disintegration/imaging"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

var supportedImageExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".bmp": true, ".gif": true,
	".webp": true, ".tif": true, ".tiff": true,
}

type processedInput struct {
	Source             string  `json:"source"`
	Path               string  `json:"path"`
	OriginalSize       string  `json:"original_size,omitempty"`
	ProcessedSize      string  `json:"processed_size,omitempty"`
	Format             string  `json:"format,omitempty"`
	Resized            bool    `json:"resized,omitempty"`
	MaxInputSide       int     `json:"max_input_side,omitempty"`
	MaxInputMegapixels float64 `json:"max_input_megapixels,omitempty"`
	Preprocessed       bool    `json:"preprocessed"`
}

type maskMetadata struct {
	Source      any        `json:"source"`
	Mode        string     `json:"mode"`
	Path        string     `json:"path"`
	DrawnSource string     `json:"drawn_source,omitempty"`
	InputSize   string     `json:"input_size"`
	Invert      bool       `json:"invert"`
	Feather     float64    `json:"feather"`
	Rect        *rectangle `json:"rect"`
	Circle      *circle    `json:"circle"`
	Semantics   string     `json:"semantics"`
	Overlay     string     `json:"overlay,omitempty"`
}

func validateExistingFile(path, label string) error {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("%s does not exist or is not a file: %s", label, path)
	}
	if info.Size() <= 0 {
		return fmt.Errorf("%s is empty: %s", label, path)
	}
	return nil
}

func validateImageFile(path, label string) error {
	if err := validateExistingFile(path, label); err != nil {
		return err
	}
	if !supportedImageExtensions[strings.ToLower(filepath.Ext(path))] {
		return fmt.Errorf("%s must be a supported image file: %s", label, path)
	}
	return nil
}

func scaledDimensions(width, height, maxSide int, maxMegapixels float64) dimensions {
	maxPixels := maxMegapixels * 1_000_000
	scale := math.Min(1, math.Min(float64(maxSide)/float64(max(width, height)), math.Sqrt(maxPixels/float64(width*height))))
	if scale >= 1 {
		return dimensions{Width: width, Height: height}
	}
	return dimensions{Width: max(1, int(math.Round(float64(width)*scale))), Height: max(1, int(math.Round(float64(height)*scale)))}
}

func hasTransparency(source *image.NRGBA) bool {
	for index := 3; index < len(source.Pix); index += 4 {
		if source.Pix[index] < 255 {
			return true
		}
	}
	return false
}

func preprocessInputs(values options, stem string) ([]string, []processedInput, string, error) {
	if values.NoPreprocess {
		metadata := make([]processedInput, len(values.Images))
		for index, item := range values.Images {
			metadata[index] = processedInput{Source: item, Path: item, Preprocessed: false}
		}
		return append([]string(nil), values.Images...), metadata, "", nil
	}
	if len(values.Images) == 0 {
		return []string{}, []processedInput{}, "", nil
	}
	processedDirectory, err := os.MkdirTemp("", "vk-gpt-image2-inputs-")
	if err != nil {
		return nil, nil, "", err
	}
	cleanupOnError := true
	defer func() {
		if cleanupOnError {
			_ = os.RemoveAll(processedDirectory)
		}
	}()
	paths := make([]string, 0, len(values.Images))
	metadata := make([]processedInput, 0, len(values.Images))
	for index, sourcePath := range values.Images {
		opened, err := imaging.Open(sourcePath, imaging.AutoOrientation(true))
		if err != nil {
			return nil, nil, "", fmt.Errorf("open %s: %w", sourcePath, err)
		}
		source := imaging.Clone(opened)
		original := source.Bounds().Size()
		target := scaledDimensions(original.X, original.Y, values.MaxInputSide, values.MaxInputMegapixels)
		resized := target.Width != original.X || target.Height != original.Y
		if resized {
			source = imaging.Resize(source, target.Width, target.Height, imaging.Lanczos)
		}
		transparent := hasTransparency(source)
		extension := ".jpg"
		formatName := "JPEG"
		if transparent {
			extension = ".png"
			formatName = "PNG"
		}
		outputPath := filepath.Join(processedDirectory, fmt.Sprintf("%s_image_%d%s", stem, index+1, extension))
		file, err := os.Create(outputPath)
		if err != nil {
			return nil, nil, "", err
		}
		if transparent {
			err = png.Encode(file, source)
		} else {
			err = jpeg.Encode(file, source, &jpeg.Options{Quality: values.JPEGQuality})
		}
		closeErr := file.Close()
		if err != nil {
			return nil, nil, "", err
		}
		if closeErr != nil {
			return nil, nil, "", closeErr
		}
		paths = append(paths, outputPath)
		metadata = append(metadata, processedInput{
			Source: sourcePath, Path: outputPath, OriginalSize: fmt.Sprintf("%dx%d", original.X, original.Y),
			ProcessedSize: target.String(), Format: formatName, Resized: resized,
			MaxInputSide: values.MaxInputSide, MaxInputMegapixels: values.MaxInputMegapixels, Preprocessed: true,
		})
	}
	cleanupOnError = false
	return paths, metadata, processedDirectory, nil
}

func imageDimensions(path string) (dimensions, error) {
	file, err := os.Open(path)
	if err != nil {
		return dimensions{}, err
	}
	defer file.Close()
	config, _, err := image.DecodeConfig(file)
	if err != nil {
		return dimensions{}, err
	}
	return dimensions{Width: config.Width, Height: config.Height}, nil
}

func alphaFromMaskFile(path string, target dimensions) ([]uint8, error) {
	opened, err := imaging.Open(path, imaging.AutoOrientation(true))
	if err != nil {
		return nil, err
	}
	source := imaging.Clone(opened)
	if source.Bounds().Dx() != target.Width || source.Bounds().Dy() != target.Height {
		source = imaging.Resize(source, target.Width, target.Height, imaging.Lanczos)
	}
	alpha := make([]uint8, target.Width*target.Height)
	transparent := hasTransparency(source)
	for y := 0; y < target.Height; y++ {
		for x := 0; x < target.Width; x++ {
			pixel := source.NRGBAAt(x, y)
			if transparent {
				alpha[y*target.Width+x] = pixel.A
			} else {
				gray := uint8((299*uint32(pixel.R) + 587*uint32(pixel.G) + 114*uint32(pixel.B)) / 1000)
				alpha[y*target.Width+x] = 255 - gray
			}
		}
	}
	return alpha, nil
}

func autoAlphaMask(mode string, target dimensions, sourcePath string, rect *rectangle, circ *circle) ([]uint8, error) {
	alpha := make([]uint8, target.Width*target.Height)
	initial := uint8(255)
	if mode == "full" || mode == "border" {
		initial = 0
	}
	for index := range alpha {
		alpha[index] = initial
	}
	fillRect := func(x, y, width, height int, value uint8) {
		for row := y; row < y+height; row++ {
			for column := x; column < x+width; column++ {
				alpha[row*target.Width+column] = value
			}
		}
	}
	switch mode {
	case "full":
	case "center":
		width := int(math.Round(float64(target.Width) * 0.6))
		height := int(math.Round(float64(target.Height) * 0.6))
		fillRect((target.Width-width)/2, (target.Height-height)/2, width, height, 0)
	case "border":
		insetX := int(math.Round(float64(target.Width) * 0.15))
		insetY := int(math.Round(float64(target.Height) * 0.15))
		fillRect(insetX, insetY, target.Width-2*insetX, target.Height-2*insetY, 255)
	case "rect":
		if rect == nil {
			return nil, fmt.Errorf("--mask-auto rect requires --mask-rect X,Y,W,H")
		}
		if rect.X+rect.Width > target.Width || rect.Y+rect.Height > target.Height {
			return nil, fmt.Errorf("--mask-rect exceeds first input image size %s", target.String())
		}
		fillRect(rect.X, rect.Y, rect.Width, rect.Height, 0)
	case "circle":
		if circ == nil {
			return nil, fmt.Errorf("--mask-auto circle requires --mask-circle X,Y,R")
		}
		if circ.X-circ.Radius < 0 || circ.Y-circ.Radius < 0 || circ.X+circ.Radius >= target.Width || circ.Y+circ.Radius >= target.Height {
			return nil, fmt.Errorf("--mask-circle exceeds first input image size %s", target.String())
		}
		for y := circ.Y - circ.Radius; y <= circ.Y+circ.Radius; y++ {
			for x := circ.X - circ.Radius; x <= circ.X+circ.Radius; x++ {
				if (x-circ.X)*(x-circ.X)+(y-circ.Y)*(y-circ.Y) <= circ.Radius*circ.Radius {
					alpha[y*target.Width+x] = 0
				}
			}
		}
	case "alpha":
		opened, err := imaging.Open(sourcePath, imaging.AutoOrientation(true))
		if err != nil {
			return nil, err
		}
		source := imaging.Clone(opened)
		if !hasTransparency(source) {
			return nil, fmt.Errorf("--mask-auto alpha requires the first input image to have transparency")
		}
		if source.Bounds().Dx() != target.Width || source.Bounds().Dy() != target.Height {
			source = imaging.Resize(source, target.Width, target.Height, imaging.Lanczos)
		}
		for y := 0; y < target.Height; y++ {
			for x := 0; x < target.Width; x++ {
				alpha[y*target.Width+x] = source.NRGBAAt(x, y).A
			}
		}
	default:
		return nil, fmt.Errorf("unsupported --mask-auto mode: %s", mode)
	}
	return alpha, nil
}

func gaussianKernel(sigma float64) []float64 {
	radius := max(1, int(math.Ceil(3*sigma)))
	kernel := make([]float64, radius*2+1)
	total := 0.0
	for index := -radius; index <= radius; index++ {
		value := math.Exp(-float64(index*index) / (2 * sigma * sigma))
		kernel[index+radius] = value
		total += value
	}
	for index := range kernel {
		kernel[index] /= total
	}
	return kernel
}

func blurAlpha(source []uint8, size dimensions, sigma float64) []uint8 {
	if sigma <= 0 {
		return append([]uint8(nil), source...)
	}
	kernel := gaussianKernel(math.Max(0.3, sigma))
	radius := len(kernel) / 2
	horizontal := make([]float64, len(source))
	for y := 0; y < size.Height; y++ {
		for x := 0; x < size.Width; x++ {
			value := 0.0
			for offset := -radius; offset <= radius; offset++ {
				sampleX := min(max(x+offset, 0), size.Width-1)
				value += float64(source[y*size.Width+sampleX]) * kernel[offset+radius]
			}
			horizontal[y*size.Width+x] = value
		}
	}
	result := make([]uint8, len(source))
	for y := 0; y < size.Height; y++ {
		for x := 0; x < size.Width; x++ {
			value := 0.0
			for offset := -radius; offset <= radius; offset++ {
				sampleY := min(max(y+offset, 0), size.Height-1)
				value += horizontal[sampleY*size.Width+x] * kernel[offset+radius]
			}
			result[y*size.Width+x] = uint8(math.Round(min(max(value, 0), 255)))
		}
	}
	return result
}

func saveAlphaMask(alpha []uint8, size dimensions, outputPath string, invert bool, feather float64) error {
	processed := append([]uint8(nil), alpha...)
	if invert {
		for index := range processed {
			processed[index] = 255 - processed[index]
		}
	}
	processed = blurAlpha(processed, size, feather)
	mask := image.NewNRGBA(image.Rect(0, 0, size.Width, size.Height))
	for y := 0; y < size.Height; y++ {
		for x := 0; x < size.Width; x++ {
			mask.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: processed[y*size.Width+x]})
		}
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	file, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	encodeErr := png.Encode(file, mask)
	closeErr := file.Close()
	if encodeErr != nil {
		return encodeErr
	}
	return closeErr
}

func prepareMask(values options, stem string) (string, *maskMetadata, error) {
	if values.Mask == "" && values.MaskAuto == "" {
		return "", nil, nil
	}
	target, err := imageDimensions(values.Images[0])
	if err != nil {
		return "", nil, err
	}
	var alpha []uint8
	var source any
	mode := values.MaskAuto
	if values.Mask != "" {
		mode = "file"
		source = values.Mask
		alpha, err = alphaFromMaskFile(values.Mask, target)
	} else {
		alpha, err = autoAlphaMask(values.MaskAuto, target, values.Images[0], values.MaskRect, values.MaskCircle)
	}
	if err != nil {
		return "", nil, err
	}
	outputPath := filepath.Join(values.OutputDir, "generated-masks", stem+"_mask.png")
	if err := saveAlphaMask(alpha, target, outputPath, values.MaskInvert, values.MaskFeather); err != nil {
		return "", nil, err
	}
	metadata := &maskMetadata{
		Source: source, Mode: mode, Path: outputPath, InputSize: target.String(), Invert: values.MaskInvert,
		Feather: values.MaskFeather, Rect: values.MaskRect, Circle: values.MaskCircle,
		Semantics: "transparent pixels are edited; white non-alpha masks become edit areas",
	}
	return outputPath, metadata, nil
}

func createMaskOverlay(imagePath, maskPath, outputPath string) error {
	openedBase, err := imaging.Open(imagePath, imaging.AutoOrientation(true))
	if err != nil {
		return err
	}
	base := imaging.Clone(openedBase)
	openedMask, err := imaging.Open(maskPath)
	if err != nil {
		return err
	}
	mask := imaging.Clone(openedMask)
	if mask.Bounds().Size() != base.Bounds().Size() {
		mask = imaging.Resize(mask, base.Bounds().Dx(), base.Bounds().Dy(), imaging.Lanczos)
	}
	result := image.NewNRGBA(base.Bounds())
	for y := 0; y < base.Bounds().Dy(); y++ {
		for x := 0; x < base.Bounds().Dx(); x++ {
			pixel := base.NRGBAAt(x, y)
			maskAlpha := mask.NRGBAAt(x, y).A
			opacity := float64(255-maskAlpha) / 255 * 0.45
			result.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(255*opacity + float64(pixel.R)*(1-opacity))),
				G: uint8(math.Round(float64(pixel.G) * (1 - opacity))),
				B: uint8(math.Round(float64(pixel.B) * (1 - opacity))), A: 255,
			})
		}
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	return imaging.Save(result, outputPath)
}

func cropResize(sourcePath, outputPath string, target dimensions) error {
	source, err := imaging.Open(sourcePath, imaging.AutoOrientation(true))
	if err != nil {
		return err
	}
	result := imaging.Fill(source, target.Width, target.Height, imaging.Center, imaging.Lanczos)
	return imaging.Save(result, outputPath)
}
