package services

import (
	"archive/tar"
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"go-hephaestus/internal/core/domain"
)

func TestSingleFileTar(t *testing.T) {
	content := "CREATE TABLE t();"
	stream := SingleFileTar("backup.sql", strings.NewReader(content), int64(len(content)), time.Unix(0, 0))
	reader := tar.NewReader(stream)
	header, err := reader.Next()
	if err != nil {
		t.Fatalf("no tar header: %v", err)
	}
	if header.Name != "backup.sql" {
		t.Fatalf("name = %q", header.Name)
	}
	got, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != content {
		t.Fatalf("content = %q", got)
	}
	if _, err := reader.Next(); err != io.EOF {
		t.Fatalf("expected EOF, got %v", err)
	}
}

// Exercises the real hijacked exec path when a Docker socket is available.
func TestLocalExecAgainstDocker(t *testing.T) {
	if _, err := os.Stat("/var/run/docker.sock"); err != nil {
		t.Skip("no Docker socket")
	}
	s := &DockerService{}
	conn := &domain.DockerConnection{ID: "test", HostType: "local", SocketPath: "/var/run/docker.sock"}
	client, baseURL := s.getLocalHTTPClient(conn)
	resp, err := client.Get(baseURL + "/v1.43/containers/json")
	if err != nil {
		t.Skipf("docker daemon unreachable: %v", err)
	}
	var list []struct {
		ID string `json:"Id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&list)
	resp.Body.Close()
	if len(list) == 0 {
		t.Skip("no running containers")
	}

	exec, err := s.startLocalExec(context.Background(), conn, list[0].ID, 80, 24)
	if err != nil {
		t.Fatalf("start exec: %v", err)
	}
	defer exec.Close()

	if _, err := exec.Write([]byte("echo HCP_EXEC_OK; exit\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, 4096)
	var out strings.Builder
	for {
		n, err := exec.Read(buf)
		out.Write(buf[:n])
		if err != nil || strings.Contains(out.String(), "HCP_EXEC_OK") {
			break
		}
	}
	if !strings.Contains(out.String(), "HCP_EXEC_OK") {
		t.Fatalf("unexpected output: %q", out.String())
	}
}
