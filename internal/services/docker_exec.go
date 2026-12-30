package services

import (
	"archive/tar"
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go-hephaestus/internal/core/domain"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// ContainerExec is a bidirectional stream into a shell running inside a container.
// It is TTY-backed, so the remote side echoes and prints a prompt.
type ContainerExec struct {
	reader   *bufio.Reader
	writer   io.Writer
	resizeFn func(cols, rows int) error
	closeFn  func() error
}

func (e *ContainerExec) Read(p []byte) (int, error)  { return e.reader.Read(p) }
func (e *ContainerExec) Write(p []byte) (int, error) { return e.writer.Write(p) }

func (e *ContainerExec) Resize(cols, rows int) error {
	if e.resizeFn == nil {
		return nil
	}
	return e.resizeFn(cols, rows)
}

func (e *ContainerExec) Close() error {
	if e.closeFn == nil {
		return nil
	}
	fn := e.closeFn
	e.closeFn = nil
	return fn()
}

// StartContainerExec opens an interactive shell in a running container.
func (s *DockerService) StartContainerExec(ctx context.Context, connectionID, containerID string, cols, rows int) (*ContainerExec, error) {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return nil, err
	}
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		return s.startSSHExec(ctx, conn, containerID, cols, rows)
	}
	return s.startLocalExec(ctx, conn, containerID, cols, rows)
}

func (s *DockerService) startLocalExec(ctx context.Context, conn *domain.DockerConnection, containerID string, cols, rows int) (*ContainerExec, error) {
	client, baseURL := s.getLocalHTTPClient(conn)

	createBody, _ := json.Marshal(map[string]interface{}{
		"AttachStdin":  true,
		"AttachStdout": true,
		"AttachStderr": true,
		"Tty":          true,
		"Cmd":          []string{"/bin/sh"},
		"Env":          []string{"TERM=xterm-256color"},
	})
	req, err := http.NewRequestWithContext(ctx, "POST", fmt.Sprintf("%s/v1.43/containers/%s/exec", baseURL, url.PathEscape(containerID)), strings.NewReader(string(createBody)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to create exec session: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("failed to create exec session (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var created struct {
		ID string `json:"Id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil || created.ID == "" {
		return nil, errors.New("docker returned an empty exec id")
	}

	network, addr := "unix", conn.SocketPath
	if network == "unix" && addr == "" {
		addr = "/var/run/docker.sock"
	}
	if conn.HostType == "tcp" && conn.TcpURL != "" {
		parsed, err := url.Parse(conn.TcpURL)
		if err != nil {
			return nil, fmt.Errorf("invalid Docker daemon URL: %w", err)
		}
		network, addr = "tcp", parsed.Host
	}
	nc, err := net.DialTimeout(network, addr, 10*time.Second)
	if err != nil {
		killExec(client, baseURL, created.ID)
		return nil, fmt.Errorf("failed to reach Docker daemon for exec: %w", err)
	}

	startJSON, _ := json.Marshal(map[string]interface{}{
		"Detach":      false,
		"Tty":         true,
		"ConsoleSize": []int{rows, cols}, // Docker expects [height, width]
	})
	// The Docker start endpoint hijacks the connection, so the request is written raw.
	request := fmt.Sprintf(
		"POST /v1.43/exec/%s/start HTTP/1.1\r\nHost: docker\r\nContent-Type: application/json\r\nConnection: Upgrade\r\nUpgrade: tcp\r\nContent-Length: %d\r\n\r\n%s",
		url.PathEscape(created.ID), len(startJSON), string(startJSON),
	)
	if _, err := nc.Write([]byte(request)); err != nil {
		_ = nc.Close()
		return nil, fmt.Errorf("failed to start exec session: %w", err)
	}

	reader := bufio.NewReader(nc)
	statusLine, err := reader.ReadString('\n')
	if err != nil {
		_ = nc.Close()
		return nil, fmt.Errorf("failed to read exec handshake: %w", err)
	}
	if !strings.Contains(statusLine, "101") && !strings.Contains(statusLine, "200") {
		_ = nc.Close()
		return nil, fmt.Errorf("exec start rejected: %s", strings.TrimSpace(statusLine))
	}
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			_ = nc.Close()
			return nil, fmt.Errorf("failed to read exec handshake headers: %w", err)
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}

	return &ContainerExec{
		reader: reader,
		writer: nc,
		resizeFn: func(c, r int) error {
			return resizeExec(client, baseURL, created.ID, c, r)
		},
		closeFn: func() error {
			killExec(client, baseURL, created.ID)
			return nc.Close()
		},
	}, nil
}

func resizeExec(client *http.Client, baseURL, execID string, cols, rows int) error {
	req, err := http.NewRequest("POST", fmt.Sprintf("%s/v1.43/exec/%s/resize?h=%d&w=%d", baseURL, url.PathEscape(execID), rows, cols), nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

func killExec(client *http.Client, baseURL, execID string) {
	req, err := http.NewRequest("POST", fmt.Sprintf("%s/v1.43/exec/%s/kill", baseURL, url.PathEscape(execID)), nil)
	if err != nil {
		return
	}
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	_ = resp.Body.Close()
}

func (s *DockerService) startSSHExec(ctx context.Context, conn *domain.DockerConnection, containerID string, cols, rows int) (*ContainerExec, error) {
	remoteHost, err := s.resolveRemoteHost(ctx, conn)
	if err != nil {
		return nil, err
	}
	client, err := s.sshService.Dial(remoteHost)
	if err != nil {
		return nil, fmt.Errorf("SSH connection failed: %w", err)
	}

	session, err := client.NewSession()
	if err != nil {
		_ = client.Close()
		return nil, err
	}
	if err := session.RequestPty("xterm-256color", rows, cols, ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}); err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, fmt.Errorf("failed to request PTY: %w", err)
	}

	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	session.Stdin = inR
	session.Stdout = outW
	session.Stderr = outW

	sudoCmd := "docker"
	if remoteHost.Username != "root" {
		sudoCmd = "sudo -S -p '' docker"
	}
	dockerCmd := fmt.Sprintf("%s exec -it %s /bin/sh", sudoCmd, shellQuote(containerID))
	go func() {
		if err := session.Run(dockerCmd); err != nil {
			_, _ = outW.Write([]byte(fmt.Sprintf("\r\n[exec error] %v\r\n", err)))
		}
		_ = outW.Close()
	}()

	// When sudo asks, the password travels over the same stdin the shell uses afterwards.
	if remoteHost.Username != "root" && remoteHost.Password != nil && *remoteHost.Password != "" {
		_, _ = inW.Write([]byte(*remoteHost.Password + "\n"))
	}

	return &ContainerExec{
		reader: bufio.NewReader(outR),
		writer: inW,
		resizeFn: func(c, r int) error {
			return session.WindowChange(r, c)
		},
		closeFn: func() error {
			_ = inW.Close()
			_ = session.Close()
			_ = client.Close()
			return nil
		},
	}, nil
}

// UploadToContainer extracts a tar stream into destPath inside the container,
// creating the directory when missing.
func (s *DockerService) UploadToContainer(ctx context.Context, connectionID, containerID, destPath string, src io.Reader) error {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return err
	}
	if destPath == "" {
		destPath = "/tmp"
	}

	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		return s.uploadViaSSH(ctx, conn, containerID, destPath, src)
	}

	client, baseURL := s.getLocalStreamingHTTPClient(conn)
	req, err := http.NewRequestWithContext(ctx, "PUT", fmt.Sprintf("%s/v1.43/containers/%s/archive?path=%s", baseURL, url.PathEscape(containerID), url.QueryEscape(destPath)), src)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-tar")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to upload archive: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("upload failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}

func (s *DockerService) uploadViaSSH(ctx context.Context, conn *domain.DockerConnection, containerID, destPath string, src io.Reader) error {
	remoteHost, err := s.resolveRemoteHost(ctx, conn)
	if err != nil {
		return err
	}
	client, err := s.sshService.Dial(remoteHost)
	if err != nil {
		return fmt.Errorf("SSH connection failed: %w", err)
	}
	defer client.Close()

	escapedDest := strings.ReplaceAll(destPath, "'", "'\\''")
	cid := shellQuote(containerID)
	tmpPath := fmt.Sprintf("/tmp/hcp-upload-%d.tar", time.Now().UnixNano())

	// Upload to a temp file first: the sudo password travels on stdin, so stdin
	// cannot also carry the tar stream for `docker exec -i`.
	sftpClient, err := sftp.NewClient(client)
	if err != nil {
		return fmt.Errorf("SFTP session failed: %w", err)
	}
	defer sftpClient.Close()
	tmpFile, err := sftpClient.Create(tmpPath)
	if err != nil {
		return fmt.Errorf("cannot create temp upload file: %w", err)
	}
	if _, err := io.Copy(tmpFile, src); err != nil {
		tmpFile.Close()
		_ = sftpClient.Remove(tmpPath)
		return fmt.Errorf("upload copy failed: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		_ = sftpClient.Remove(tmpPath)
		return fmt.Errorf("upload close failed: %w", err)
	}

	script := fmt.Sprintf(`%s
_run_sudo docker exec -i %s sh -c 'mkdir -p "%s" && tar -xf - -C "%s"' < %s
rc=$?
rm -f %s
exit $rc`, buildSudoWrapper(), cid, escapedDest, escapedDest, tmpPath, tmpPath)

	_, stderr, exitCode, err := s.sshService.ExecuteCommandWithStdin(remoteHost, script, sudoStdin(remoteHost.Password))
	if err != nil {
		return fmt.Errorf("upload failed: %w (stderr: %s)", err, strings.TrimSpace(stderr))
	}
	if exitCode != 0 {
		return fmt.Errorf("upload failed (exit %d): %s", exitCode, strings.TrimSpace(stderr))
	}
	return nil
}

// SingleFileTar wraps one reader as a tar archive whose entry name is name.
func SingleFileTar(name string, src io.Reader, size int64, modTime time.Time) io.Reader {
	pr, pw := io.Pipe()
	go func() {
		tw := tar.NewWriter(pw)
		header := &tar.Header{Name: name, Mode: 0o644, Size: size, ModTime: modTime}
		if err := tw.WriteHeader(header); err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		if _, err := io.Copy(tw, src); err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		_ = pw.CloseWithError(tw.Close())
	}()
	return pr
}
