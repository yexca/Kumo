package images

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const maxSignatureBytes = 4096

var executableExtensions = map[string]bool{
	".bat": true,
	".cmd": true,
	".com": true,
	".dll": true,
	".exe": true,
	".jar": true,
	".msi": true,
	".ps1": true,
	".scr": true,
	".sh":  true,
}

type UploadError struct {
	Code    string
	Message string
}

func (e UploadError) Error() string {
	return e.Code + ": " + e.Message
}

func uploadError(code, message string) UploadError {
	return UploadError{Code: code, Message: message}
}

type validationResult struct {
	SanitizedBase string
	MIMEType      string
	Extension     string
}

func ValidateTempFile(path, originalFilename string, svgEnabled bool) (validationResult, error) {
	base, ext, err := sanitizeOriginalFilename(originalFilename)
	if err != nil {
		return validationResult{}, err
	}
	if executableExtensions[ext] {
		return validationResult{}, uploadError("executable_rejected", "Executable files are not allowed.")
	}

	f, err := os.Open(path)
	if err != nil {
		return validationResult{}, fmt.Errorf("open temp upload: %w", err)
	}
	defer f.Close()

	header := make([]byte, maxSignatureBytes)
	n, err := io.ReadFull(f, header)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return validationResult{}, fmt.Errorf("read upload signature: %w", err)
	}
	header = header[:n]
	if len(header) == 0 {
		return validationResult{}, uploadError("invalid_upload_type", "Unsupported image type.")
	}
	if looksExecutable(header, ext, path) {
		return validationResult{}, uploadError("executable_rejected", "Executable files are not allowed.")
	}
	if looksSVG(header) {
		if !svgEnabled {
			return validationResult{}, uploadError("svg_disabled", "SVG upload is disabled.")
		}
		return validationResult{}, uploadError("svg_sanitization_failed", "SVG sanitization is not available.")
	}

	mimeType, normalizedExt := detectImage(header)
	if mimeType == "" {
		return validationResult{}, uploadError("invalid_upload_type", "Unsupported image type.")
	}
	return validationResult{
		SanitizedBase: base,
		MIMEType:      mimeType,
		Extension:     normalizedExt,
	}, nil
}

func sanitizeOriginalFilename(name string) (string, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsRune(name, 0) {
		return "", "", uploadError("invalid_filename", "Invalid filename.")
	}
	if strings.ContainsAny(name, `/\`) || filepath.Base(name) != name {
		return "", "", uploadError("invalid_filename", "Invalid filename.")
	}
	ext := strings.ToLower(filepath.Ext(name))
	rawBase := strings.TrimSuffix(name, filepath.Ext(name))
	safe := make([]rune, 0, len(rawBase))
	lastUnderscore := false
	for _, r := range rawBase {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '.'
		if ok {
			safe = append(safe, r)
			lastUnderscore = false
			continue
		}
		if !lastUnderscore {
			safe = append(safe, '_')
			lastUnderscore = true
		}
	}
	base := strings.Trim(string(safe), "._-")
	if base == "" {
		base = "image"
	}
	return base, ext, nil
}

func sanitizeRelativePath(path string) (string, error) {
	path = strings.TrimSpace(strings.ReplaceAll(path, "\\", "/"))
	if path == "" {
		return "", nil
	}
	if strings.ContainsRune(path, 0) || strings.HasPrefix(path, "/") {
		return "", uploadError("invalid_relative_path", "Invalid relative path.")
	}
	clean := filepath.ToSlash(filepath.Clean(path))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", uploadError("invalid_relative_path", "Invalid relative path.")
	}
	return clean, nil
}

func sanitizeDisplayName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(name)
	safe := make([]rune, 0, len(name))
	lastUnderscore := false
	for _, r := range name {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '.'
		if ok {
			safe = append(safe, r)
			lastUnderscore = false
			continue
		}
		if !lastUnderscore {
			safe = append(safe, '_')
			lastUnderscore = true
		}
	}
	return strings.Trim(string(safe), "._-")
}

func detectImage(header []byte) (string, string) {
	if len(header) >= 3 && header[0] == 0xff && header[1] == 0xd8 && header[2] == 0xff {
		return "image/jpeg", "jpg"
	}
	if len(header) >= 8 && bytes.Equal(header[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return "image/png", "png"
	}
	if len(header) >= 6 && (bytes.Equal(header[:6], []byte("GIF87a")) || bytes.Equal(header[:6], []byte("GIF89a"))) {
		return "image/gif", "gif"
	}
	if len(header) >= 12 && bytes.Equal(header[:4], []byte("RIFF")) && bytes.Equal(header[8:12], []byte("WEBP")) {
		return "image/webp", "webp"
	}
	if len(header) >= 12 && bytes.Equal(header[4:8], []byte("ftyp")) {
		brandData := header[8:min(len(header), 64)]
		if bytes.Contains(brandData, []byte("avif")) || bytes.Contains(brandData, []byte("avis")) {
			return "image/avif", "avif"
		}
	}
	return "", ""
}

func looksExecutable(header []byte, ext, path string) bool {
	if len(header) >= 2 && (bytes.Equal(header[:2], []byte("MZ")) || bytes.Equal(header[:2], []byte("#!"))) {
		return true
	}
	if len(header) >= 4 {
		magic4 := header[:4]
		switch {
		case bytes.Equal(magic4, []byte{0x7f, 'E', 'L', 'F'}):
			return true
		case bytes.Equal(magic4, []byte{0xfe, 0xed, 0xfa, 0xce}),
			bytes.Equal(magic4, []byte{0xce, 0xfa, 0xed, 0xfe}),
			bytes.Equal(magic4, []byte{0xfe, 0xed, 0xfa, 0xcf}),
			bytes.Equal(magic4, []byte{0xcf, 0xfa, 0xed, 0xfe}),
			bytes.Equal(magic4, []byte{0xca, 0xfe, 0xba, 0xbe}):
			return true
		}
	}
	if len(header) >= 8 && bytes.Equal(header[:8], []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}) {
		return true
	}
	trimmed := strings.TrimSpace(strings.ToLower(string(header[:min(len(header), 512)])))
	if strings.HasPrefix(trimmed, "@echo off") ||
		strings.HasPrefix(trimmed, "powershell") ||
		strings.HasPrefix(trimmed, "param(") {
		return true
	}
	if len(header) >= 4 && bytes.Equal(header[:4], []byte("PK\x03\x04")) {
		return ext == ".jar" || zipLooksLikeJar(path)
	}
	return false
}

func zipLooksLikeJar(path string) bool {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return false
	}
	defer reader.Close()
	for _, file := range reader.File {
		name := strings.ToUpper(file.Name)
		if name == "META-INF/MANIFEST.MF" || strings.HasSuffix(name, ".CLASS") {
			return true
		}
	}
	return false
}

func looksSVG(header []byte) bool {
	snippet := strings.ToLower(string(header[:min(len(header), 1024)]))
	snippet = strings.TrimSpace(snippet)
	return strings.HasPrefix(snippet, "<svg") || (strings.HasPrefix(snippet, "<?xml") && strings.Contains(snippet, "<svg"))
}
