package dockerpreview

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/yalama34/orchestrator/internal/domain"
)

const (
	MaxFiles        = 256
	MaxContextBytes = 16 << 20
)

var ErrInvalidContext = errors.New("invalid build context")
var frontendDirective = regexp.MustCompile(`(?im)^\s*(?:#|//)\s*syntax\s*=`)

// BuildContext creates an archive exclusively from the supplied artifact snapshot.
func BuildContext(artifacts []domain.Artifact) ([]byte, error) {
	files := make(map[string]string, len(artifacts))
	size := 0
	for _, artifact := range artifacts {
		name := artifact.Filename
		if !validPath(name) {
			return nil, fmt.Errorf("%w: invalid path %q", ErrInvalidContext, name)
		}
		if excluded(name) {
			continue
		}
		if _, ok := files[name]; ok {
			return nil, fmt.Errorf("%w: duplicate path %q", ErrInvalidContext, name)
		}
		files[name] = artifact.Content
		size += len(artifact.Content)
		if len(files) > MaxFiles || size > MaxContextBytes {
			return nil, fmt.Errorf("%w: size or file count exceeded", ErrInvalidContext)
		}
	}
	if _, ok := files["Dockerfile"]; !ok {
		return nil, fmt.Errorf("%w: root Dockerfile is required", ErrInvalidContext)
	}
	if invalidDockerfile(files["Dockerfile"]) {
		return nil, fmt.Errorf("%w: custom Dockerfile frontend is not allowed", ErrInvalidContext)
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	var out bytes.Buffer
	writer := tar.NewWriter(&out)
	for _, name := range names {
		content := files[name]
		if err := writer.WriteHeader(&tar.Header{Name: name, Mode: 0644, Size: int64(len(content))}); err != nil {
			return nil, err
		}
		if _, err := writer.Write([]byte(content)); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func validPath(name string) bool {
	return name != "." && len(name) <= 512 && fs.ValidPath(name) &&
		!strings.ContainsAny(name, "\\:") && strings.IndexFunc(name, unicode.IsControl) < 0
}

func excluded(name string) bool {
	for _, part := range strings.Split(name, "/") {
		lower := strings.ToLower(part)
		switch lower {
		case ".git", ".ssh", ".docker", ".env", ".netrc", ".pypirc", ".npmrc", ".git-credentials", "id_rsa", "id_ed25519":
			return true
		}
		if strings.HasPrefix(lower, ".env.") || strings.HasSuffix(lower, ".key") || strings.HasSuffix(lower, ".pem") {
			return true
		}
	}
	return strings.EqualFold(path.Base(name), "Dockerfile.rego")
}
