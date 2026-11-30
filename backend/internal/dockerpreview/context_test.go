package dockerpreview

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/yalama34/orchestrator/internal/domain"
)

func TestBuildContext(t *testing.T) {
	data, err := BuildContext([]domain.Artifact{
		{Filename: "Dockerfile", Content: "FROM scratch"},
		{Filename: "app/main.go", Content: "main"},
		{Filename: ".env", Content: "secret"},
		{Filename: ".git/config", Content: "secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	reader := tar.NewReader(bytes.NewReader(data))
	files := map[string]string{}
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		files[header.Name] = string(body)
	}
	if len(files) != 2 || files["Dockerfile"] != "FROM scratch" || files["app/main.go"] != "main" {
		t.Fatalf("unexpected files: %v", files)
	}
	for _, artifacts := range [][]domain.Artifact{
		{{Filename: "../secret"}, {Filename: "Dockerfile"}},
		{{Filename: "Dockerfile"}, {Filename: "Dockerfile"}},
		{{Filename: "app/main.go"}},
		{{Filename: "Dockerfile", Content: "# syntax=example.com/custom\nFROM scratch"}},
	} {
		if _, err := BuildContext(artifacts); !errors.Is(err, ErrInvalidContext) {
			t.Fatalf("expected invalid context, got %v", err)
		}
	}
}
