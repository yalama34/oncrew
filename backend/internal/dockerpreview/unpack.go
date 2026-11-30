package dockerpreview

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func unpack(bundle []byte, dir string) error {
	reader := tar.NewReader(bytes.NewReader(bundle))
	seen := make(map[string]bool)
	var size int64
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return ErrInvalidContext
		}
		name := header.Name
		if header.Typeflag != tar.TypeReg || !validPath(name) || excluded(name) || seen[name] ||
			len(seen) >= MaxFiles || header.Size < 0 || header.Size > MaxContextBytes-size {
			return ErrInvalidContext
		}
		seen[name] = true
		size += header.Size
		content, err := io.ReadAll(reader)
		if err != nil {
			return err
		}
		if name == "Dockerfile" && invalidDockerfile(string(content)) {
			return ErrInvalidContext
		}
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(file, content, 0644); err != nil {
			return err
		}
	}
	if !seen["Dockerfile"] {
		return ErrInvalidContext
	}
	return nil
}

func invalidDockerfile(content string) bool {
	content = strings.TrimPrefix(content, "\ufeff")
	if strings.HasPrefix(content, "#!") {
		_, content, _ = strings.Cut(content, "\n")
	}
	return frontendDirective.MatchString(content) || strings.HasPrefix(strings.TrimSpace(content), "{")
}
