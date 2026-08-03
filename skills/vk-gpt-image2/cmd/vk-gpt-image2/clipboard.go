package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/disintegration/imaging"
)

func commandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func clipboardBackendDescription() string {
	backends := make([]string, 0, 3)
	for _, command := range []string{"powershell.exe", "osascript", "wl-paste", "xclip"} {
		if commandExists(command) {
			backends = append(backends, command)
		}
	}
	if len(backends) == 0 {
		return "none"
	}
	return strings.Join(backends, ",")
}

func toWindowsPath(path string) string {
	if !commandExists("wslpath") {
		return path
	}
	output, err := exec.Command("wslpath", "-w", path).Output()
	if err != nil || strings.TrimSpace(string(output)) == "" {
		return path
	}
	return strings.TrimSpace(string(output))
}

func saveWindowsClipboardImage(outputPath string) (bool, error) {
	executable := "powershell.exe"
	if !commandExists(executable) {
		return false, nil
	}
	script := `
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
$OutputPath = [Environment]::GetEnvironmentVariable('CODEX_CLIPBOARD_IMAGE_OUT')
$Image = [System.Windows.Forms.Clipboard]::GetImage()
if ($null -ne $Image) {
  $Image.Save($OutputPath, [System.Drawing.Imaging.ImageFormat]::Png)
  $Image.Dispose()
  exit 0
}
$Files = [System.Windows.Forms.Clipboard]::GetFileDropList()
foreach ($File in $Files) {
  if ([System.IO.File]::Exists($File) -and @('.png','.jpg','.jpeg','.bmp','.gif','.webp','.tif','.tiff') -contains [System.IO.Path]::GetExtension($File).ToLowerInvariant()) {
    $FileImage = [System.Drawing.Image]::FromFile($File)
    $FileImage.Save($OutputPath, [System.Drawing.Imaging.ImageFormat]::Png)
    $FileImage.Dispose()
    exit 0
  }
}
[Console]::Error.WriteLine('Clipboard does not contain an image or copied image file.')
exit 2`
	command := exec.Command(executable, "-NoProfile", "-STA", "-ExecutionPolicy", "Bypass", "-Command", script)
	command.Env = append(os.Environ(), "CODEX_CLIPBOARD_IMAGE_OUT="+toWindowsPath(outputPath))
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return false, fmt.Errorf("Windows clipboard: %s", strings.TrimSpace(stderr.String()))
	}
	return true, nil
}

func saveMacClipboardImage(outputPath string) (bool, error) {
	if runtime.GOOS != "darwin" || !commandExists("osascript") {
		return false, nil
	}
	script := `
set outputPath to system attribute "CODEX_CLIPBOARD_IMAGE_OUT"
try
  set imageData to the clipboard as «class PNGf»
on error
  return "NO_IMAGE"
end try
set outputFile to open for access POSIX file outputPath with write permission
try
  set eof outputFile to 0
  write imageData to outputFile
  close access outputFile
on error messageText
  try
    close access outputFile
  end try
  error messageText
end try
return "OK"`
	command := exec.Command("osascript", "-e", script)
	command.Env = append(os.Environ(), "CODEX_CLIPBOARD_IMAGE_OUT="+outputPath)
	output, err := command.CombinedOutput()
	if err != nil {
		return false, fmt.Errorf("macOS clipboard: %s", strings.TrimSpace(string(output)))
	}
	if strings.Contains(string(output), "NO_IMAGE") {
		return false, nil
	}
	return true, nil
}

func saveLinuxClipboardImage(outputPath string) (bool, error) {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return false, nil
	}
	targets := []string{"image/png", "image/jpeg", "image/bmp", "image/webp", "image/tiff"}
	for _, backend := range []string{"wl-paste", "xclip"} {
		if !commandExists(backend) {
			continue
		}
		for _, target := range targets {
			var command *exec.Cmd
			if backend == "wl-paste" {
				command = exec.Command(backend, "--no-newline", "--type", target)
			} else {
				command = exec.Command(backend, "-selection", "clipboard", "-t", target, "-o")
			}
			raw, err := command.Output()
			if err != nil || len(raw) == 0 {
				continue
			}
			if target == "image/png" {
				return true, os.WriteFile(outputPath, raw, 0o644)
			}
			imageValue, err := imaging.Decode(bytes.NewReader(raw))
			if err != nil {
				continue
			}
			return true, imaging.Save(imageValue, outputPath)
		}
	}
	return false, nil
}

func saveClipboardImage(outputPath string) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	type backend func(string) (bool, error)
	errorsFound := make([]string, 0, 3)
	for _, attempt := range []backend{saveWindowsClipboardImage, saveMacClipboardImage, saveLinuxClipboardImage} {
		ok, err := attempt(outputPath)
		if ok {
			return nil
		}
		if err != nil {
			errorsFound = append(errorsFound, err.Error())
		}
	}
	if len(errorsFound) == 0 {
		return fmt.Errorf("clipboard does not contain a readable image; no supported backend found")
	}
	return fmt.Errorf("clipboard does not contain a readable image: %s", strings.Join(errorsFound, "; "))
}
