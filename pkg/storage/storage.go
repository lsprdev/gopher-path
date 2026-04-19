// Package storage provides utilities for receiving, validating, and persisting
// uploaded files from multipart/form-data HTTP requests.
package storage

import (
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Config holds the Storage configuration.
type Config struct {
	// UploadDir is the directory where files are saved (default: "./uploads").
	UploadDir string
	// MaxFileSize in bytes (default: 10 MB).
	MaxFileSize int64
	// AllowedMIMETypes restricts accepted MIME types.
	// Leave empty to allow all types.
	AllowedMIMETypes []string
	// PreserveFilenames keeps the original filename instead of generating one.
	PreserveFilenames bool
}

// DefaultConfig returns a Config with safe defaults.
func DefaultConfig() *Config {
	return &Config{
		UploadDir:   "./uploads",
		MaxFileSize: 10 << 20, // 10 MB
	}
}

// File represents a successfully saved upload.
type File struct {
	OriginalName string `json:"original_name"`
	SavedName    string `json:"saved_name"`
	MIMEType     string `json:"mime_type"`
	Size         int64  `json:"size"`
	Path         string `json:"path"`
}

// Storage handles file upload operations.
type Storage struct {
	cfg *Config
}

// New creates a Storage and ensures the upload directory exists.
func New(cfg *Config) (*Storage, error) {
	if cfg == nil {
		cfg = DefaultConfig()
	}
	if err := os.MkdirAll(cfg.UploadDir, 0o755); err != nil {
		return nil, fmt.Errorf("storage: create upload dir %q: %w", cfg.UploadDir, err)
	}
	return &Storage{cfg: cfg}, nil
}

// Upload reads the file named fieldName from an HTTP multipart request,
// validates it, and saves it to UploadDir. Returns metadata for the saved file.
func (s *Storage) Upload(r *http.Request, fieldName string) (*File, error) {
	if err := r.ParseMultipartForm(s.cfg.MaxFileSize); err != nil {
		return nil, fmt.Errorf("storage: parse multipart: %w", err)
	}
	f, hdr, err := r.FormFile(fieldName)
	if err != nil {
		return nil, fmt.Errorf("storage: get field %q: %w", fieldName, err)
	}
	defer f.Close()
	return s.save(f, hdr)
}

// UploadMultiple processes all files with the given field name and saves them.
func (s *Storage) UploadMultiple(r *http.Request, fieldName string) ([]*File, error) {
	if err := r.ParseMultipartForm(s.cfg.MaxFileSize); err != nil {
		return nil, fmt.Errorf("storage: parse multipart: %w", err)
	}
	headers := r.MultipartForm.File[fieldName]
	if len(headers) == 0 {
		return nil, fmt.Errorf("storage: no files for field %q", fieldName)
	}
	out := make([]*File, 0, len(headers))
	for _, hdr := range headers {
		f, err := hdr.Open()
		if err != nil {
			return nil, fmt.Errorf("storage: open %q: %w", hdr.Filename, err)
		}
		saved, err := s.save(f, hdr)
		f.Close()
		if err != nil {
			return nil, err
		}
		out = append(out, saved)
	}
	return out, nil
}

// Delete removes a previously saved file by its saved name.
func (s *Storage) Delete(savedName string) error {
	return os.Remove(filepath.Join(s.cfg.UploadDir, savedName))
}

// ---- internal helpers ----

func (s *Storage) save(f multipart.File, hdr *multipart.FileHeader) (*File, error) {
	// Validate size upfront via header metadata.
	if hdr.Size > s.cfg.MaxFileSize {
		return nil, fmt.Errorf("storage: file %q (%d bytes) exceeds limit of %d bytes",
			hdr.Filename, hdr.Size, s.cfg.MaxFileSize)
	}

	// Sniff MIME type from the first 512 bytes.
	sniff := make([]byte, 512)
	n, err := f.Read(sniff)
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("storage: sniff MIME: %w", err)
	}
	mimeType := http.DetectContentType(sniff[:n])

	if err := s.validateMIME(mimeType); err != nil {
		return nil, err
	}

	// Seek back to the beginning for the full copy.
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("storage: seek: %w", err)
	}

	savedName := s.buildName(hdr.Filename)
	destPath := filepath.Join(s.cfg.UploadDir, savedName)

	dst, err := os.Create(destPath)
	if err != nil {
		return nil, fmt.Errorf("storage: create %q: %w", destPath, err)
	}
	defer dst.Close()

	size, err := io.Copy(dst, f)
	if err != nil {
		_ = os.Remove(destPath)
		return nil, fmt.Errorf("storage: write %q: %w", destPath, err)
	}

	return &File{
		OriginalName: hdr.Filename,
		SavedName:    savedName,
		MIMEType:     mimeType,
		Size:         size,
		Path:         destPath,
	}, nil
}

func (s *Storage) validateMIME(mime string) error {
	if len(s.cfg.AllowedMIMETypes) == 0 {
		return nil
	}
	for _, allowed := range s.cfg.AllowedMIMETypes {
		if strings.EqualFold(allowed, mime) {
			return nil
		}
	}
	return fmt.Errorf("storage: MIME type %q is not allowed", mime)
}

func (s *Storage) buildName(original string) string {
	ext := filepath.Ext(original)
	if s.cfg.PreserveFilenames {
		return sanitize(original)
	}
	return fmt.Sprintf("%d%s", time.Now().UnixNano(), ext)
}

func sanitize(name string) string {
	name = filepath.Base(name)
	r := strings.NewReplacer("..", "", "/", "", "\\", "", " ", "_")
	return r.Replace(name)
}
