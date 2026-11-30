package dockerpreview

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

//go:embed policy/Dockerfile.rego
var buildPolicy []byte

const (
	builderName = "oncrew-app"
	ownerLabel  = "io.oncrew.docker-preview=1"
	maxImage    = 400 << 20
)

type dockerRuntime struct {
	runnerImage  string
	bridgeVolume string
	socketDir    string
}

func docker(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.WaitDelay = 3 * time.Second
	return cmd
}

func (d dockerRuntime) prepare(ctx context.Context) error {
	args := []string{"buildx", "create", "--name", builderName, "--driver", "remote", "unix:///buildkit/buildkitd.sock"}
	if output, err := docker(ctx, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("create builder: %w: %s", err, output)
	}
	output, err := docker(ctx, "buildx", "inspect", builderName, "--bootstrap").CombinedOutput()
	if err != nil || !bytes.Contains(output, []byte("v0.35.0-oncrew.1")) || !bytes.Contains(output, []byte("cni")) {
		return fmt.Errorf("expected patched BuildKit with CNI: %s", output)
	}
	return d.removeOrphans(ctx)
}

func (d dockerRuntime) build(ctx context.Context, bundle []byte, image string, logs io.Writer) error {
	dir, err := os.MkdirTemp("", "oncrew-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	contextDir := filepath.Join(dir, "context")
	if err := os.Mkdir(contextDir, 0755); err != nil {
		return err
	}
	if err := unpack(bundle, contextDir); err != nil {
		return err
	}
	policy := filepath.Join(contextDir, "Dockerfile.rego")
	if err := os.WriteFile(policy, buildPolicy, 0600); err != nil {
		return err
	}
	archive, err := os.Create(filepath.Join(dir, "image.tar"))
	if err != nil {
		return err
	}
	defer archive.Close()
	cmd := docker(ctx, "buildx", "build", "--builder", builderName,
		"--progress", "plain", "--policy", "reset=true,strict=true,filename=Dockerfile.rego",
		"--provenance=false", "--sbom=false", "--tag", image, "--label", ownerLabel,
		"--output", "type=docker,dest=-", contextDir)
	cmd.Stdout = &boundedWriter{w: archive, remaining: maxImage}
	cmd.Stderr = logs
	if err := cmd.Run(); err != nil {
		return err
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}
	cmd = docker(ctx, "image", "load")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = archive, logs, logs
	return cmd.Run()
}

type boundedWriter struct {
	w         io.Writer
	remaining int64
}

func (w *boundedWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.remaining {
		return 0, errors.New("образ Docker больше 400 МБ")
	}
	n, err := w.w.Write(p)
	w.remaining -= int64(n)
	return n, err
}

func (d dockerRuntime) start(ctx context.Context, s *session, image string, port int) error {
	output, err := docker(ctx, "image", "inspect", "--format", "{{json .Config}}", image).Output()
	if err != nil {
		return err
	}
	var config struct {
		ExposedPorts map[string]struct{}
		Volumes      map[string]struct{}
	}
	if err := json.Unmarshal(output, &config); err != nil {
		return err
	}
	if len(config.Volumes) != 0 {
		return errors.New("превью не поддерживает VOLUME в образе")
	}
	if port == 0 {
		port = defaultPort(config.ExposedPorts)
	}
	app, bridge := resourceNames(s.ID.String())
	args := []string{"run", "-d", "--pull", "never", "--label", ownerLabel, "--name", app,
		"--network", "none", "--user", "65532:65532", "--read-only", "--cap-drop", "ALL",
		"--security-opt", "no-new-privileges", "--tmpfs", "/tmp:rw,nosuid,nodev,size=64m",
		"--cpus", "1", "--memory", "512m", "--memory-swap", "512m", "--pids-limit", "128",
		"--log-driver", "local", "--log-opt", "max-size=1m", "--log-opt", "max-file=1", "--log-opt", "compress=false",
		"--no-healthcheck", image}
	if err := runLogged(ctx, &s.log, args...); err != nil {
		return err
	}
	return runLogged(ctx, &s.log, "run", "-d", "--pull", "never", "--label", ownerLabel, "--name", bridge,
		"--network", "container:"+app, "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--memory", "48m", "--pids-limit", "32", "--log-driver", "none",
		"--mount", "type=volume,src="+d.bridgeVolume+",dst="+d.socketDir,
		d.runnerImage, "bridge", d.socket(s.ID.String()), net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}

func defaultPort(ports map[string]struct{}) int {
	result := 0
	for name := range ports {
		number, protocol, _ := strings.Cut(name, "/")
		if protocol != "tcp" {
			continue
		}
		if result != 0 {
			return 8080
		}
		result, _ = strconv.Atoi(number)
	}
	if result == 0 {
		return 8080
	}
	return result
}

func runLogged(ctx context.Context, logs io.Writer, args ...string) error {
	cmd := docker(ctx, args...)
	cmd.Stdout, cmd.Stderr = logs, logs
	return cmd.Run()
}

func resourceNames(id string) (string, string) {
	return "oncrew-app-" + id, "oncrew-bridge-" + id
}

func (d dockerRuntime) socket(id string) string {
	return filepath.Join(d.socketDir, id+".sock")
}

func (d dockerRuntime) cleanup(s *session, image string) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	app, bridge := resourceNames(s.ID.String())
	_ = docker(ctx, "rm", "-fv", bridge).Run()
	_ = docker(ctx, "rm", "-fv", app).Run()
	_ = docker(ctx, "image", "rm", image).Run()
	_ = os.Remove(d.socket(s.ID.String()))
}

func (d dockerRuntime) removeOrphans(ctx context.Context) error {
	output, err := docker(ctx, "ps", "-a", "--filter", "label="+ownerLabel, "--format", "{{.Names}}").Output()
	if err != nil {
		return err
	}
	for _, prefix := range []string{"oncrew-bridge-", "oncrew-app-"} {
		for _, name := range strings.Fields(string(output)) {
			if strings.HasPrefix(name, prefix) {
				if err := docker(ctx, "rm", "-fv", name).Run(); err != nil {
					return err
				}
			}
		}
	}
	output, err = docker(ctx, "image", "ls", "--filter", "label="+ownerLabel, "--format", "{{.Repository}}:{{.Tag}}").Output()
	if err != nil {
		return err
	}
	for _, name := range strings.Fields(string(output)) {
		if strings.HasPrefix(name, "oncrew-app-preview:") {
			if err := docker(ctx, "image", "rm", name).Run(); err != nil {
				return err
			}
		}
	}
	files, err := filepath.Glob(filepath.Join(d.socketDir, "*.sock"))
	for _, file := range files {
		if e := os.Remove(file); e != nil {
			log.Printf("[DOCKER PREVIEW] remove socket: %v", e)
		}
	}
	return err
}
