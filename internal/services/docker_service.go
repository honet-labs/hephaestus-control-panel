package services

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/repository"

	"github.com/pkg/sftp"
)

type DockerService struct {
	dockerRepo *repository.DockerRepository
	remoteRepo *repository.RemoteHostRepository
	sshService *SSHService
}

func NewDockerService(
	dockerRepo *repository.DockerRepository,
	remoteRepo *repository.RemoteHostRepository,
	sshService *SSHService,
) *DockerService {
	return &DockerService{
		dockerRepo: dockerRepo,
		remoteRepo: remoteRepo,
		sshService: sshService,
	}
}

// -------------------------------------------------------------
// Connection Resolver
// -------------------------------------------------------------

func (s *DockerService) resolveConnection(ctx context.Context, connectionID string) (*domain.DockerConnection, error) {
	if connectionID == "" || connectionID == "default" || connectionID == "active" {
		conn, err := s.dockerRepo.GetDefaultConnection(ctx)
		if err != nil {
			return nil, err
		}
		if conn == nil {
			return nil, errors.New("no active Docker connection found. Please configure a Docker host")
		}
		return conn, nil
	}

	conn, err := s.dockerRepo.GetConnectionByID(ctx, connectionID)
	if err != nil {
		return nil, err
	}
	if conn == nil {
		return nil, fmt.Errorf("docker connection '%s' not found", connectionID)
	}
	return conn, nil
}

func (s *DockerService) resolveRemoteHost(ctx context.Context, conn *domain.DockerConnection) (*domain.RemoteHostConfig, error) {
	if conn.RemoteHostID != nil && *conn.RemoteHostID != "" {
		return s.remoteRepo.GetRawByID(ctx, *conn.RemoteHostID)
	}

	if conn.SSHHost == nil || *conn.SSHHost == "" {
		return nil, errors.New("remote SSH host configuration is missing")
	}

	port := 22
	if conn.SSHPort != nil && *conn.SSHPort > 0 {
		port = *conn.SSHPort
	}
	user := "root"
	if conn.SSHUser != nil && *conn.SSHUser != "" {
		user = *conn.SSHUser
	}
	auth := "password"
	if conn.SSHAuth != nil && *conn.SSHAuth != "" {
		auth = *conn.SSHAuth
	}

	return &domain.RemoteHostConfig{
		ID:       conn.ID,
		Name:     conn.Name,
		Host:     *conn.SSHHost,
		Port:     port,
		Username: user,
		AuthType: auth,
		Password: conn.SSHPassword,
		SSHKey:   conn.SSHKey,
	}, nil
}

// shellQuote wraps a string argument in single quotes with internal single quotes safely escaped for POSIX shells.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

// validDockerRef reports whether a reference from the browser is safe to place in
// a remote shell command or a Docker API URL path. Keeping it to plain reference
// characters blocks flag injection and ".." path traversal as well as shell syntax.
func validDockerRef(ref string) bool {
	if ref == "" || strings.HasPrefix(ref, "-") || strings.Contains(ref, "..") {
		return false
	}
	for _, r := range ref {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-', r == '_', r == '.', r == ':', r == '/', r == '@':
		default:
			return false
		}
	}
	return true
}

func checkDockerRef(kind, ref string) error {
	if !validDockerRef(ref) {
		return fmt.Errorf("invalid %s reference", kind)
	}
	return nil
}

// -------------------------------------------------------------
// Remote SSH Docker Helper
// -------------------------------------------------------------

func (s *DockerService) runRemoteDockerCommand(ctx context.Context, conn *domain.DockerConnection, dockerArgs string) (string, string, error) {
	remoteHost, err := s.resolveRemoteHost(ctx, conn)
	if err != nil {
		return "", "", err
	}

	socketPath := "/var/run/docker.sock"
	if conn.SocketPath != "" {
		socketPath = conn.SocketPath
	}

	// Smart Docker Remote Wrapper:
	// 1. Export PATH so docker CLI is found across all distributions (/usr/bin, /usr/local/bin, /snap/bin)
	// 2. Set DOCKER_HOST to socketPath
	// 3. Test if user has direct permission on docker socket
	// 4. Use the configured account's existing sudo rights when needed.
	// Never mutate group membership or make the host socket world-writable.
	// The sudo password is read from stdin so it never shows in ps.
	script := fmt.Sprintf(`export PATH=$PATH:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin:/snap/bin
_SOCK=%s
export DOCKER_HOST="unix://$_SOCK"
IFS= read -r _P || _P=''

_exec_docker() {
    # 1. If running as root, execute directly
    if [ "$(id -u)" -eq 0 ]; then
        docker "$@"
        return $?
    fi

    # 2. If user already has permission on docker socket
    if docker ps >/dev/null 2>&1; then
        docker "$@"
        return $?
    fi

    # 3. Execute using existing elevation rights without changing host policy
    if [ -n "$_P" ]; then
        printf '%%s\n' "$_P" | sudo -S -p '' docker "$@"
    elif sudo -n true 2>/dev/null; then
        sudo -n docker "$@"
    else
        docker "$@"
    fi
}

_exec_docker %s
`, shellQuote(socketPath), dockerArgs)

	stdout, stderr, exitCode, err := s.sshService.ExecuteCommandWithStdin(remoteHost, script, sudoStdin(remoteHost.Password))
	if err != nil {
		return "", stderr, err
	}
	if exitCode != 0 {
		errMsg := strings.TrimSpace(stderr)
		if errMsg == "" {
			errMsg = strings.TrimSpace(stdout)
		}
		if errMsg == "" {
			errMsg = fmt.Sprintf("docker command exited with code %d", exitCode)
		}
		return stdout, stderr, errors.New(errMsg)
	}

	return stdout, stderr, nil
}

// StreamRemoteDockerSave streams `docker save <imageTag>` directly from remote SSH stdout
// with on-the-fly gzip compression, eliminating disk writes to remote /tmp and slow SFTP overhead.
func (s *DockerService) StreamRemoteDockerSave(ctx context.Context, conn *domain.DockerConnection, imageTag string, dst io.Writer, logFn func(step, status, message string)) error {
	safeLog := func(step, status, msg string) {
		if logFn != nil {
			logFn(step, status, msg)
		}
	}
	safeLog("stream", "info", fmt.Sprintf("Connecting to remote host '%s' via SSH...", conn.Name))
	remoteHost, err := s.resolveRemoteHost(ctx, conn)
	if err != nil {
		safeLog("stream", "error", fmt.Sprintf("Failed to resolve remote host: %v", err))
		return err
	}

	client, err := s.sshService.Dial(remoteHost)
	if err != nil {
		safeLog("stream", "error", fmt.Sprintf("Failed SSH connection: %v", err))
		return fmt.Errorf("failed to connect to remote host via SSH: %w", err)
	}
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		safeLog("stream", "error", fmt.Sprintf("Failed to create SSH session: %v", err))
		return fmt.Errorf("failed to create SSH session: %w", err)
	}
	defer session.Close()

	socketPath := "/var/run/docker.sock"
	if conn.SocketPath != "" {
		socketPath = conn.SocketPath
	}

	script := fmt.Sprintf(`export PATH=$PATH:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin:/snap/bin
_SOCK=%s
export DOCKER_HOST="unix://$_SOCK"
IFS= read -r _P || _P=''

if command -v gzip >/dev/null 2>&1; then
    if [ "$(id -u)" -eq 0 ] || docker ps >/dev/null 2>&1; then
        docker save %s | gzip -1
    elif [ -n "$_P" ]; then
        printf '%%s\n' "$_P" | sudo -S -p '' docker save %s | gzip -1
    elif sudo -n true 2>/dev/null; then
        sudo -n docker save %s | gzip -1
    else
        docker save %s | gzip -1
    fi
else
    if [ "$(id -u)" -eq 0 ] || docker ps >/dev/null 2>&1; then
        docker save %s
    elif [ -n "$_P" ]; then
        printf '%%s\n' "$_P" | sudo -S -p '' docker save %s
    elif sudo -n true 2>/dev/null; then
        sudo -n docker save %s
    else
        docker save %s
    fi
fi
`, shellQuote(socketPath),
		shellQuote(imageTag), shellQuote(imageTag), shellQuote(imageTag), shellQuote(imageTag),
		shellQuote(imageTag), shellQuote(imageTag), shellQuote(imageTag), shellQuote(imageTag),
	)

	stdoutPipe, err := session.StdoutPipe()
	if err != nil {
		return fmt.Errorf("failed to get SSH stdout pipe: %w", err)
	}

	var stderrBuf bytes.Buffer
	session.Stderr = &stderrBuf
	session.Stdin = strings.NewReader(sudoStdin(remoteHost.Password))

	safeLog("stream", "progress", fmt.Sprintf("Executing remote command: docker save %s | gzip -1", imageTag))
	if err := session.Start(script); err != nil {
		safeLog("stream", "error", fmt.Sprintf("Failed to start remote docker save: %v", err))
		return fmt.Errorf("failed to start remote docker save: %w", err)
	}

	br := bufio.NewReader(stdoutPipe)
	magic, err := br.Peek(2)
	var errCopy error
	if err == nil && len(magic) == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
		safeLog("stream", "progress", "Gzip compressed stream detected. Decompressing and streaming into image tar archive...")
		gzR, gzErr := gzip.NewReader(br)
		if gzErr != nil {
			return fmt.Errorf("failed to initialize gzip decompressor: %w", gzErr)
		}
		defer gzR.Close()
		_, errCopy = io.Copy(dst, gzR)
	} else {
		safeLog("stream", "progress", "Streaming raw tar bytes from remote host...")
		_, errCopy = io.Copy(dst, br)
	}

	errWait := session.Wait()
	if errCopy != nil {
		safeLog("stream", "error", fmt.Sprintf("Streaming copy interrupted: %v", errCopy))
		return fmt.Errorf("failed during remote image stream copy: %w", errCopy)
	}
	if errWait != nil {
		errStr := strings.TrimSpace(stderrBuf.String())
		if errStr != "" {
			safeLog("stream", "error", fmt.Sprintf("Remote command stderr: %s", errStr))
			return fmt.Errorf("remote docker save failed: %s (%w)", errStr, errWait)
		}
		return fmt.Errorf("remote docker save failed: %w", errWait)
	}

	safeLog("stream", "success", "Remote image stream completed and successfully written to disk.")
	return nil
}

// StreamRemoteDockerLoad streams uncompressed/compressed image.tar into remote `docker load` via SSH stdin
func (s *DockerService) StreamRemoteDockerLoad(ctx context.Context, conn *domain.DockerConnection, src io.Reader, logFn func(step, status, message string)) error {
	safeLog := func(step, status, msg string) {
		if logFn != nil {
			logFn(step, status, msg)
		}
	}
	safeLog("load", "info", fmt.Sprintf("Connecting to target Docker host '%s' via SSH...", conn.Name))
	remoteHost, err := s.resolveRemoteHost(ctx, conn)
	if err != nil {
		safeLog("load", "error", fmt.Sprintf("Failed to resolve target host: %v", err))
		return err
	}

	client, err := s.sshService.Dial(remoteHost)
	if err != nil {
		safeLog("load", "error", fmt.Sprintf("Failed to establish SSH connection: %v", err))
		return fmt.Errorf("failed to connect to remote host via SSH: %w", err)
	}
	defer client.Close()

	socketPath := "/var/run/docker.sock"
	if conn.SocketPath != "" {
		socketPath = conn.SocketPath
	}

	// Stage the image on the remote host: the sudo password must travel on
	// stdin, so stdin cannot also carry the tar stream.
	tmpPath := fmt.Sprintf("/tmp/hcp-load-%d.tar", time.Now().UnixNano())
	sftpClient, err := sftp.NewClient(client)
	if err != nil {
		return fmt.Errorf("failed to open SFTP session: %w", err)
	}
	defer sftpClient.Close()
	tmpFile, err := sftpClient.Create(tmpPath)
	if err != nil {
		return fmt.Errorf("cannot create remote temp file: %w", err)
	}
	if _, err := io.Copy(tmpFile, src); err != nil {
		tmpFile.Close()
		_ = sftpClient.Remove(tmpPath)
		return fmt.Errorf("failed to upload image stream: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		_ = sftpClient.Remove(tmpPath)
		return fmt.Errorf("failed to close remote temp file: %w", err)
	}
	defer func() { _ = sftpClient.Remove(tmpPath) }()

	quotedTmp := shellQuote(tmpPath)
	script := fmt.Sprintf(`export PATH=$PATH:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin:/snap/bin
_SOCK=%s
export DOCKER_HOST="unix://$_SOCK"
IFS= read -r _P || _P=''

if [ "$(id -u)" -eq 0 ] || docker ps >/dev/null 2>&1; then
    docker load < %s
elif [ -n "$_P" ]; then
    printf '%%s\n' "$_P" | sudo -S -p '' sh -c 'docker load < %s'
elif sudo -n true 2>/dev/null; then
    sudo -n sh -c 'docker load < %s'
else
    docker load < %s
fi
`, shellQuote(socketPath), quotedTmp, quotedTmp, quotedTmp, quotedTmp)

	safeLog("load", "progress", "Loading image tar into remote Docker daemon...")
	stdout, stderr, exitCode, err := s.sshService.ExecuteCommandWithStdin(remoteHost, script, sudoStdin(remoteHost.Password))
	if logFn != nil {
		for _, line := range strings.Split(strings.TrimSpace(stdout+"\n"+stderr), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				safeLog("load", "progress", line)
			}
		}
	}
	if err != nil {
		safeLog("load", "error", fmt.Sprintf("Command failed: %v", err))
		return fmt.Errorf("remote docker load failed: %w", err)
	}
	if exitCode != 0 {
		errStr := strings.TrimSpace(stderr)
		if errStr != "" {
			safeLog("load", "error", fmt.Sprintf("Remote stderr: %s", errStr))
			return fmt.Errorf("remote docker load failed: %s", errStr)
		}
		return fmt.Errorf("remote docker load failed (exit %d)", exitCode)
	}

	safeLog("load", "success", "OCI image unpacked and loaded successfully into remote Docker daemon.")
	return nil
}

// -------------------------------------------------------------
// Container Operations
// -------------------------------------------------------------

// ListContainers retrieves container list from the target Docker host
func (s *DockerService) ListContainers(ctx context.Context, connectionID string, all bool) ([]domain.DockerContainer, error) {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return nil, err
	}

	var containers []domain.DockerContainer
	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		containers, err = s.listContainersSSH(ctx, conn, all)
	} else {
		containers, err = s.listContainersLocal(ctx, conn, all)
	}
	if err != nil {
		return nil, err
	}

	// Enrich containers with ownership and visibility from database metadata and labels
	metaMap, _ := s.dockerRepo.ListContainerMetadata(ctx, conn.ID)
	for i := range containers {
		c := &containers[i]
		cleanName := strings.TrimPrefix(c.Name, "/")

		if meta, found := metaMap[c.ID]; found {
			c.Visibility = meta.Visibility
			c.UserID = meta.UserID
			c.OwnerUsername = meta.Username
		} else if len(c.ID) >= 12 && metaMap[c.ID[:12]] != nil {
			meta := metaMap[c.ID[:12]]
			c.Visibility = meta.Visibility
			c.UserID = meta.UserID
			c.OwnerUsername = meta.Username
		} else if metaMap["name:"+cleanName] != nil {
			meta := metaMap["name:"+cleanName]
			c.Visibility = meta.Visibility
			c.UserID = meta.UserID
			c.OwnerUsername = meta.Username
		}

		// Fallback to container labels
		if c.Visibility == "" && c.Labels != nil {
			if v, ok := c.Labels["hephaestus.visibility"]; ok && v != "" {
				c.Visibility = v
			}
			if uName, ok := c.Labels["hephaestus.creator_username"]; ok && uName != "" && c.OwnerUsername == "" {
				c.OwnerUsername = uName
			}
			if uIDStr, ok := c.Labels["hephaestus.creator_id"]; ok && uIDStr != "" && c.UserID == nil {
				if id, convErr := strconv.Atoi(uIDStr); convErr == nil {
					c.UserID = &id
				}
			}
		}

		// Preexisting or system containers without explicit ownership default to administrator and private visibility
		if c.OwnerUsername == "" && c.UserID == nil {
			c.OwnerUsername = "administrator"
		}
		if c.Visibility == "" {
			c.Visibility = "private"
		}
	}

	return containers, nil
}

func (s *DockerService) listContainersLocal(ctx context.Context, conn *domain.DockerConnection, all bool) ([]domain.DockerContainer, error) {
	client, baseURL := s.getLocalHTTPClient(conn)
	url := fmt.Sprintf("%s/v1.43/containers/json?all=%t", baseURL, all)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to communicate with Docker daemon socket (%s): %w", conn.SocketPath, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("docker returned HTTP %d: %s", resp.StatusCode, string(body))
	}

	var raw []struct {
		ID      string   `json:"Id"`
		Names   []string `json:"Names"`
		Image   string   `json:"Image"`
		ImageID string   `json:"ImageID"`
		Command string   `json:"Command"`
		Created int64    `json:"Created"`
		State   string   `json:"State"`
		Status  string   `json:"Status"`
		Ports   []struct {
			IP          string `json:"IP"`
			PrivatePort int    `json:"PrivatePort"`
			PublicPort  int    `json:"PublicPort"`
			Type        string `json:"Type"`
		} `json:"Ports"`
		Labels          map[string]string `json:"Labels"`
		NetworkSettings struct {
			Networks map[string]struct {
				IPAddress string `json:"IPAddress"`
			} `json:"Networks"`
		} `json:"NetworkSettings"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}

	containers := make([]domain.DockerContainer, 0, len(raw))
	for _, r := range raw {
		name := ""
		if len(r.Names) > 0 {
			name = strings.TrimPrefix(r.Names[0], "/")
		}

		ports := make([]domain.DockerContainerPort, 0, len(r.Ports))
		for _, p := range r.Ports {
			ports = append(ports, domain.DockerContainerPort{
				IP:          p.IP,
				PrivatePort: p.PrivatePort,
				PublicPort:  p.PublicPort,
				Type:        p.Type,
			})
		}

		var netNames []string
		ipAddr := ""
		for netName, netData := range r.NetworkSettings.Networks {
			netNames = append(netNames, netName)
			if ipAddr == "" && netData.IPAddress != "" {
				ipAddr = netData.IPAddress
			}
		}

		containers = append(containers, domain.DockerContainer{
			ID:        r.ID,
			Names:     r.Names,
			Name:      name,
			Image:     r.Image,
			ImageID:   r.ImageID,
			Command:   r.Command,
			Created:   r.Created,
			State:     r.State,
			Status:    r.Status,
			Ports:     ports,
			Networks:  netNames,
			IPAddress: ipAddr,
			Labels:    r.Labels,
		})
	}

	return containers, nil
}

func (s *DockerService) listContainersSSH(ctx context.Context, conn *domain.DockerConnection, all bool) ([]domain.DockerContainer, error) {
	allFlag := ""
	if all {
		allFlag = "-a"
	}
	stdout, _, err := s.runRemoteDockerCommand(ctx, conn, fmt.Sprintf("ps %s --no-trunc --format '{{json .}}'", allFlag))
	if err != nil {
		return nil, fmt.Errorf("remote docker ps failed: %w", err)
	}

	var containers []domain.DockerContainer
	scanner := bufio.NewScanner(strings.NewReader(stdout))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		var item struct {
			ID       string `json:"ID"`
			Names    string `json:"Names"`
			Image    string `json:"Image"`
			ImageID  string `json:"ImageID"`
			Command  string `json:"Command"`
			Created  string `json:"CreatedAt"`
			State    string `json:"State"`
			Status   string `json:"Status"`
			Ports    string `json:"Ports"`
			Networks string `json:"Networks"`
			Labels   string `json:"Labels"`
		}

		if err := json.Unmarshal([]byte(line), &item); err == nil {
			state := strings.ToLower(item.State)
			if state == "" {
				if strings.HasPrefix(strings.ToLower(item.Status), "up") {
					state = "running"
				} else {
					state = "exited"
				}
			}

			var netNames []string
			if item.Networks != "" {
				for _, n := range strings.Split(item.Networks, ",") {
					n = strings.TrimSpace(n)
					if n != "" {
						netNames = append(netNames, n)
					}
				}
			}

			labelsMap := make(map[string]string)
			if item.Labels != "" {
				for _, p := range strings.Split(item.Labels, ",") {
					parts := strings.SplitN(p, "=", 2)
					if len(parts) == 2 {
						labelsMap[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
					}
				}
			}

			createdUnix := parseDockerTime(item.Created)

			imgID := item.ImageID
			if imgID == "" && strings.HasPrefix(item.Image, "sha256:") {
				imgID = item.Image
			}

			containers = append(containers, domain.DockerContainer{
				ID:       item.ID,
				Names:    []string{"/" + item.Names},
				Name:     item.Names,
				Image:    item.Image,
				ImageID:  imgID,
				Command:  item.Command,
				Created:  createdUnix,
				State:    state,
				Status:   item.Status,
				Ports:    parsePortsString(item.Ports),
				Networks: netNames,
				Labels:   labelsMap,
			})
		}
	}

	return containers, nil
}

// -------------------------------------------------------------
// Container Lifecycle Actions (Start, Stop, Restart, Pause, Unpause, Delete)
// -------------------------------------------------------------

func (s *DockerService) StartContainer(ctx context.Context, connectionID, containerID string) error {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return err
	}
	if err := checkDockerRef("container", containerID); err != nil {
		return err
	}

	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		_, _, err := s.runRemoteDockerCommand(ctx, conn, fmt.Sprintf("start %s", shellQuote(containerID)))
		return err
	}

	return s.doLocalPost(ctx, conn, fmt.Sprintf("/v1.43/containers/%s/start", url.PathEscape(containerID)), nil)
}

func (s *DockerService) StopContainer(ctx context.Context, connectionID, containerID string) error {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return err
	}
	if err := checkDockerRef("container", containerID); err != nil {
		return err
	}

	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		_, _, err := s.runRemoteDockerCommand(ctx, conn, fmt.Sprintf("stop %s", shellQuote(containerID)))
		return err
	}

	return s.doLocalPost(ctx, conn, fmt.Sprintf("/v1.43/containers/%s/stop?t=10", url.PathEscape(containerID)), nil)
}

func (s *DockerService) RestartContainer(ctx context.Context, connectionID, containerID string) error {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return err
	}
	if err := checkDockerRef("container", containerID); err != nil {
		return err
	}

	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		_, _, err := s.runRemoteDockerCommand(ctx, conn, fmt.Sprintf("restart %s", shellQuote(containerID)))
		return err
	}

	return s.doLocalPost(ctx, conn, fmt.Sprintf("/v1.43/containers/%s/restart?t=10", url.PathEscape(containerID)), nil)
}

func (s *DockerService) PauseContainer(ctx context.Context, connectionID, containerID string) error {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return err
	}
	if err := checkDockerRef("container", containerID); err != nil {
		return err
	}

	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		_, _, err := s.runRemoteDockerCommand(ctx, conn, fmt.Sprintf("pause %s", shellQuote(containerID)))
		return err
	}

	return s.doLocalPost(ctx, conn, fmt.Sprintf("/v1.43/containers/%s/pause", url.PathEscape(containerID)), nil)
}

func (s *DockerService) UnpauseContainer(ctx context.Context, connectionID, containerID string) error {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return err
	}
	if err := checkDockerRef("container", containerID); err != nil {
		return err
	}

	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		_, _, err := s.runRemoteDockerCommand(ctx, conn, fmt.Sprintf("unpause %s", shellQuote(containerID)))
		return err
	}

	return s.doLocalPost(ctx, conn, fmt.Sprintf("/v1.43/containers/%s/unpause", url.PathEscape(containerID)), nil)
}

func (s *DockerService) RemoveContainer(ctx context.Context, connectionID, containerID string, force bool) error {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return err
	}
	if err := checkDockerRef("container", containerID); err != nil {
		return err
	}

	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		forceFlag := ""
		if force {
			forceFlag = "-f"
		}
		_, _, err := s.runRemoteDockerCommand(ctx, conn, fmt.Sprintf("rm %s %s", forceFlag, shellQuote(containerID)))
		return err
	}

	client, baseURL := s.getLocalHTTPClient(conn)
	url := fmt.Sprintf("%s/v1.43/containers/%s?v=1&force=%t", baseURL, url.PathEscape(containerID), force)
	req, err := http.NewRequestWithContext(ctx, "DELETE", url, nil)
	if err != nil {
		return err
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("failed to remove container (%d): %s", resp.StatusCode, string(body))
	}

	_ = s.dockerRepo.DeleteContainerMetadata(ctx, conn.ID, containerID)
	return nil
}

func (s *DockerService) UpdateContainerVisibility(ctx context.Context, connectionID, containerID, visibility, name string, userID *int, username string) error {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return err
	}
	return s.dockerRepo.UpdateContainerVisibility(ctx, conn.ID, containerID, visibility, name, userID, username)
}

func (s *DockerService) ListShares(ctx context.Context, connectionID, containerID string) ([]domain.DockerContainerShare, error) {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return nil, err
	}
	return s.dockerRepo.ListShares(ctx, conn.ID, containerID)
}

func (s *DockerService) AddShare(ctx context.Context, connectionID, containerID string, targetUserID int, permission string, sharedBy int) error {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return err
	}
	return s.dockerRepo.AddShare(ctx, conn.ID, containerID, targetUserID, permission, sharedBy)
}

func (s *DockerService) DeleteShare(ctx context.Context, connectionID, containerID string, targetUserID int) error {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return err
	}
	return s.dockerRepo.DeleteShare(ctx, conn.ID, containerID, targetUserID)
}

// -------------------------------------------------------------
// Container Logs & Stats
// -------------------------------------------------------------

func (s *DockerService) GetContainerLogs(ctx context.Context, connectionID, containerID string, tail int) (string, error) {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return "", err
	}
	if err := checkDockerRef("container", containerID); err != nil {
		return "", err
	}

	if tail <= 0 {
		tail = 200
	}

	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		stdout, stderr, err := s.runRemoteDockerCommand(ctx, conn, fmt.Sprintf("logs --tail %d %s", tail, shellQuote(containerID)))
		if err != nil {
			return "", err
		}
		if stdout != "" && stderr != "" {
			return stdout + "\n" + stderr, nil
		}
		if stdout != "" {
			return stdout, nil
		}
		return stderr, nil
	}

	client, baseURL := s.getLocalHTTPClient(conn)
	url := fmt.Sprintf("%s/v1.43/containers/%s/logs?stdout=1&stderr=1&tail=%d", baseURL, url.PathEscape(containerID), tail)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "", err
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	// Clean docker log multiplexed headers (8-byte header per frame)
	clean := cleanDockerLogStream(body)
	return clean, nil
}

func parseHumanSizeToBytes(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "0" || s == "0B" {
		return 0
	}
	var numStr, unitStr string
	for i, r := range s {
		if (r >= '0' && r <= '9') || r == '.' {
			numStr += string(r)
		} else {
			unitStr = strings.TrimSpace(s[i:])
			break
		}
	}
	val, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return 0
	}
	unitLower := strings.ToLower(unitStr)
	switch {
	case strings.HasPrefix(unitLower, "tib") || strings.HasPrefix(unitLower, "tb"):
		return int64(val * 1024 * 1024 * 1024 * 1024)
	case strings.HasPrefix(unitLower, "gib") || strings.HasPrefix(unitLower, "gb"):
		return int64(val * 1024 * 1024 * 1024)
	case strings.HasPrefix(unitLower, "mib") || strings.HasPrefix(unitLower, "mb"):
		return int64(val * 1024 * 1024)
	case strings.HasPrefix(unitLower, "kib") || strings.HasPrefix(unitLower, "kb"):
		return int64(val * 1024)
	default:
		return int64(val)
	}
}

func (s *DockerService) GetContainerStats(ctx context.Context, connectionID, containerID string) (*domain.DockerContainerStats, error) {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return nil, err
	}
	if err := checkDockerRef("container", containerID); err != nil {
		return nil, err
	}

	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		stdout, _, err := s.runRemoteDockerCommand(ctx, conn, fmt.Sprintf(`stats --no-stream --format '{{json .}}' %s`, shellQuote(containerID)))
		if err != nil {
			return nil, err
		}

		var statsItem struct {
			Name     string `json:"Name"`
			CPUPerc  string `json:"CPUPerc"`
			MemPerc  string `json:"MemPerc"`
			MemUsage string `json:"MemUsage"`
			NetIO    string `json:"NetIO"`
			BlockIO  string `json:"BlockIO"`
			PIDs     string `json:"PIDs"`
		}
		_ = json.Unmarshal([]byte(strings.TrimSpace(stdout)), &statsItem)

		cpuVal, _ := strconv.ParseFloat(strings.TrimSuffix(statsItem.CPUPerc, "%"), 64)
		memPercVal, _ := strconv.ParseFloat(strings.TrimSuffix(statsItem.MemPerc, "%"), 64)

		var memUsageBytes, memLimitBytes int64
		if strings.Contains(statsItem.MemUsage, "/") {
			parts := strings.Split(statsItem.MemUsage, "/")
			if len(parts) >= 2 {
				memUsageBytes = parseHumanSizeToBytes(parts[0])
				memLimitBytes = parseHumanSizeToBytes(parts[1])
			}
		}

		var netRxBytes, netTxBytes int64
		if strings.Contains(statsItem.NetIO, "/") {
			parts := strings.Split(statsItem.NetIO, "/")
			if len(parts) >= 2 {
				netRxBytes = parseHumanSizeToBytes(parts[0])
				netTxBytes = parseHumanSizeToBytes(parts[1])
			}
		}

		var blockReadBytes, blockWriteBytes int64
		if strings.Contains(statsItem.BlockIO, "/") {
			parts := strings.Split(statsItem.BlockIO, "/")
			if len(parts) >= 2 {
				blockReadBytes = parseHumanSizeToBytes(parts[0])
				blockWriteBytes = parseHumanSizeToBytes(parts[1])
			}
		}

		pidsVal, _ := strconv.Atoi(strings.TrimSpace(statsItem.PIDs))

		return &domain.DockerContainerStats{
			ContainerID:   containerID,
			Name:          statsItem.Name,
			CPUPercent:    cpuVal,
			MemoryUsageMB: float64(memUsageBytes) / (1024 * 1024),
			MemoryLimitMB: float64(memLimitBytes) / (1024 * 1024),
			MemoryPercent: memPercVal,
			NetworkRxMB:   float64(netRxBytes) / (1024 * 1024),
			NetworkTxMB:   float64(netTxBytes) / (1024 * 1024),
			MemUsage:      memUsageBytes,
			MemLimit:      memLimitBytes,
			MemPercent:    memPercVal,
			NetRx:         netRxBytes,
			NetTx:         netTxBytes,
			BlockRead:     blockReadBytes,
			BlockWrite:    blockWriteBytes,
			Pids:          pidsVal,
		}, nil
	}

	client, baseURL := s.getLocalHTTPClient(conn)
	url := fmt.Sprintf("%s/v1.43/containers/%s/stats?stream=0", baseURL, url.PathEscape(containerID))
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var raw struct {
		CPUStats struct {
			CPUUsage struct {
				TotalUsage uint64 `json:"total_usage"`
			} `json:"cpu_usage"`
			SystemCPUUsage uint64 `json:"system_cpu_usage"`
			OnlineCPUs     uint32 `json:"online_cpus"`
		} `json:"cpu_stats"`
		PreCPUStats struct {
			CPUUsage struct {
				TotalUsage uint64 `json:"total_usage"`
			} `json:"cpu_usage"`
			SystemCPUUsage uint64 `json:"system_cpu_usage"`
		} `json:"precpu_stats"`
		MemoryStats struct {
			Usage uint64 `json:"usage"`
			Limit uint64 `json:"limit"`
		} `json:"memory_stats"`
		Networks map[string]struct {
			RxBytes uint64 `json:"rx_bytes"`
			TxBytes uint64 `json:"tx_bytes"`
		} `json:"networks"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}

	// CPU % Calculation
	cpuDelta := float64(raw.CPUStats.CPUUsage.TotalUsage) - float64(raw.PreCPUStats.CPUUsage.TotalUsage)
	systemDelta := float64(raw.CPUStats.SystemCPUUsage) - float64(raw.PreCPUStats.SystemCPUUsage)
	cpuPercent := 0.0
	onlineCPUs := float64(raw.CPUStats.OnlineCPUs)
	if onlineCPUs == 0 {
		onlineCPUs = 1
	}
	if systemDelta > 0 && cpuDelta > 0 {
		cpuPercent = (cpuDelta / systemDelta) * onlineCPUs * 100.0
	}

	// Memory MB
	memUsageMB := float64(raw.MemoryStats.Usage) / (1024 * 1024)
	memLimitMB := float64(raw.MemoryStats.Limit) / (1024 * 1024)
	memPercent := 0.0
	if memLimitMB > 0 {
		memPercent = (memUsageMB / memLimitMB) * 100.0
	}

	// Network
	var rxBytes, txBytes uint64
	for _, n := range raw.Networks {
		rxBytes += n.RxBytes
		txBytes += n.TxBytes
	}

	return &domain.DockerContainerStats{
		ContainerID:   containerID,
		CPUPercent:    cpuPercent,
		MemoryUsageMB: memUsageMB,
		MemoryLimitMB: memLimitMB,
		MemoryPercent: memPercent,
		NetworkRxMB:   float64(rxBytes) / (1024 * 1024),
		NetworkTxMB:   float64(txBytes) / (1024 * 1024),
		MemUsage:      int64(raw.MemoryStats.Usage),
		MemLimit:      int64(raw.MemoryStats.Limit),
		MemPercent:    memPercent,
		NetRx:         int64(rxBytes),
		NetTx:         int64(txBytes),
	}, nil
}

// -------------------------------------------------------------
// Images Management (List, Pull, Remove)
// -------------------------------------------------------------

func (s *DockerService) ListImages(ctx context.Context, connectionID string) ([]domain.DockerImage, error) {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return nil, err
	}

	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		stdout, _, err := s.runRemoteDockerCommand(ctx, conn, "images --no-trunc --format '{{json .}}'")
		if err != nil {
			return nil, err
		}

		var images []domain.DockerImage
		scanner := bufio.NewScanner(strings.NewReader(stdout))
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			var item struct {
				ID           string `json:"ID"`
				Repository   string `json:"Repository"`
				Tag          string `json:"Tag"`
				Image        string `json:"Image"`
				Size         string `json:"Size"`
				VirtualSize  string `json:"VirtualSize"`
				DiskUsage    string `json:"DiskUsage"`
				ContentSize  string `json:"ContentSize"`
				CreatedAt    string `json:"CreatedAt"`
				CreatedSince string `json:"CreatedSince"`
			}
			if err := json.Unmarshal([]byte(line), &item); err == nil {
				tag := ""
				if item.Repository != "" && item.Tag != "" {
					tag = fmt.Sprintf("%s:%s", item.Repository, item.Tag)
				} else if item.Image != "" {
					tag = item.Image
				} else if item.Repository != "" {
					tag = item.Repository
				} else {
					tag = "<none>:<none>"
				}

				sizeStr := item.Size
				if sizeStr == "" || sizeStr == "0B" || sizeStr == "0 B" || sizeStr == "N/A" {
					if item.VirtualSize != "" && item.VirtualSize != "0B" && item.VirtualSize != "0 B" && item.VirtualSize != "N/A" {
						sizeStr = item.VirtualSize
					} else if item.DiskUsage != "" {
						sizeStr = item.DiskUsage
					} else if item.ContentSize != "" {
						sizeStr = item.ContentSize
					}
				}
				sizeBytes, sizeMB := parseImageSize(sizeStr)
				createdUnix := parseDockerTime(item.CreatedAt)

				images = append(images, domain.DockerImage{
					ID:          item.ID,
					RepoTags:    []string{tag},
					Size:        sizeBytes,
					SizeMB:      sizeMB,
					VirtualSize: sizeBytes,
					Created:     createdUnix,
					CreatedStr:  item.CreatedAt,
				})
			}
		}
		return images, nil
	}

	client, baseURL := s.getLocalHTTPClient(conn)
	url := fmt.Sprintf("%s/v1.43/images/json", baseURL)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var raw []struct {
		ID          string   `json:"Id"`
		RepoTags    []string `json:"RepoTags"`
		Size        int64    `json:"Size"`
		VirtualSize int64    `json:"VirtualSize"`
		Created     int64    `json:"Created"`
		Containers  int      `json:"Containers"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}

	images := make([]domain.DockerImage, 0, len(raw))
	for _, r := range raw {
		vSize := r.VirtualSize
		if vSize == 0 {
			vSize = r.Size
		}
		images = append(images, domain.DockerImage{
			ID:          r.ID,
			RepoTags:    r.RepoTags,
			Size:        r.Size,
			SizeMB:      float64(r.Size) / (1024 * 1024),
			VirtualSize: vSize,
			Created:     r.Created,
			Containers:  r.Containers,
		})
	}
	return images, nil
}

func (s *DockerService) PullImage(ctx context.Context, connectionID, imageName string) error {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return err
	}

	imageName = strings.TrimSpace(imageName)
	if imageName == "" {
		return errors.New("image name is required")
	}
	if err := checkDockerRef("image", imageName); err != nil {
		return err
	}

	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		_, _, err := s.runRemoteDockerCommand(ctx, conn, fmt.Sprintf("pull %s", shellQuote(imageName)))
		return err
	}

	client, baseURL := s.getLocalHTTPClient(conn)
	url := fmt.Sprintf("%s/v1.43/images/create?fromImage=%s", baseURL, url.QueryEscape(imageName))
	req, err := http.NewRequestWithContext(ctx, "POST", url, nil)
	if err != nil {
		return err
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("failed to pull image (%d): %s", resp.StatusCode, string(body))
	}
	return nil
}

func (s *DockerService) RemoveImage(ctx context.Context, connectionID, imageID string, force bool) error {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return err
	}
	if err := checkDockerRef("image", imageID); err != nil {
		return err
	}

	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		forceFlag := ""
		if force {
			forceFlag = "-f"
		}
		_, _, err := s.runRemoteDockerCommand(ctx, conn, fmt.Sprintf("rmi %s %s", forceFlag, shellQuote(imageID)))
		return err
	}

	client, baseURL := s.getLocalHTTPClient(conn)
	url := fmt.Sprintf("%s/v1.43/images/%s?force=%t", baseURL, url.PathEscape(imageID), force)
	req, err := http.NewRequestWithContext(ctx, "DELETE", url, nil)
	if err != nil {
		return err
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("failed to remove image (%d): %s", resp.StatusCode, string(body))
	}
	return nil
}

// -------------------------------------------------------------
// Deploy New Container
// -------------------------------------------------------------

// validateVolumeBindings blocks bind mounts that would grant host root access
func validateVolumeBindings(binds []string) error {
	blocked := []string{
		"/", "/etc", "/root", "/home", "/usr", "/bin", "/sbin", "/lib", "/lib64",
		"/boot", "/proc", "/sys", "/dev", "/var/run", "/var/lib/docker",
	}
	for _, bind := range binds {
		hostPath := strings.TrimSpace(strings.SplitN(bind, ":", 2)[0])
		if hostPath == "" {
			continue
		}
		clean := filepath.Clean(hostPath)
		if strings.Contains(clean, "docker.sock") {
			return fmt.Errorf("volume binding to the Docker socket is not allowed: %s", bind)
		}
		for _, b := range blocked {
			if clean == b || strings.HasPrefix(clean, b+"/") {
				return fmt.Errorf("volume binding to a protected host path is not allowed: %s", bind)
			}
		}
	}
	return nil
}

func (s *DockerService) DeployContainer(ctx context.Context, connectionID string, req domain.DeployContainerRequest) (string, error) {
	return s.DeployContainerStream(ctx, connectionID, req, func(step, status, message string) {})
}

// DeployContainerStream deploys a container while streaming live deployment progress events
func (s *DockerService) DeployContainerStream(ctx context.Context, connectionID string, req domain.DeployContainerRequest, logFn func(step, status, message string)) (string, error) {
	req.Normalize()

	if err := validateVolumeBindings(req.VolumeBindings); err != nil {
		return "", err
	}

	if logFn == nil {
		logFn = func(step, status, message string) {}
	}

	logFn("init", "info", "Initializing container deployment specification...")

	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		logFn("init", "error", fmt.Sprintf("Failed to resolve Docker connection: %v", err))
		return "", err
	}

	if strings.TrimSpace(req.Image) == "" {
		logFn("init", "error", "Docker image name is required")
		return "", errors.New("image is required")
	}

	var cmdParts []string
	if len(req.CommandArgs) > 0 {
		cmdParts = req.CommandArgs
	} else if strings.TrimSpace(req.Command) != "" {
		parsed, err := SplitCommand(req.Command)
		if err != nil {
			logFn("init", "error", fmt.Sprintf("Invalid command: %v", err))
			return "", err
		}
		cmdParts = parsed
	}

	// -------------------------------------------------------------
	// Remote Host / SSH Deployment
	// -------------------------------------------------------------
	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		remoteHost, err := s.resolveRemoteHost(ctx, conn)
		if err != nil {
			logFn("ssh", "error", fmt.Sprintf("Failed to resolve remote host: %v", err))
			return "", err
		}

		logFn("check", "info", fmt.Sprintf("Connected to remote host '%s' via SSH.", remoteHost.Name))

		// 1. Pull Image on Remote Host with Live Streaming
		logFn("pull", "info", fmt.Sprintf("Checking and pulling image '%s' on remote host...", req.Image))
		pullScript := fmt.Sprintf("docker pull %s", shellQuote(req.Image))
		if conn.SocketPath != "" {
			pullScript = fmt.Sprintf("DOCKER_HOST=unix://%s %s", shellQuote(conn.SocketPath), pullScript)
		}

		_, errPull := s.sshService.ExecuteCommandStream(remoteHost, pullScript, func(line string) {
			trimmed := strings.TrimSpace(line)
			if trimmed != "" {
				logFn("pull", "progress", trimmed)
			}
		})
		if errPull != nil {
			logFn("pull", "error", fmt.Sprintf("Warning: docker pull encountered issue: %v, attempting to continue...", errPull))
		} else {
			logFn("pull", "success", fmt.Sprintf("Image '%s' ready on remote host.", req.Image))
		}

		// 2. Remove existing container if name collision
		if req.Name != "" {
			rmArgs := fmt.Sprintf("rm -f %s", shellQuote(req.Name))
			_, _, _ = s.runRemoteDockerCommand(ctx, conn, rmArgs)
		}

		// 3. Run Container
		action := "run -d"
		if req.StartAfter != nil && !*req.StartAfter {
			action = "create"
		}
		args := []string{action}
		if req.Name != "" {
			args = append(args, fmt.Sprintf("--name %s", shellQuote(req.Name)))
		}
		if req.RestartPolicy != "" && req.RestartPolicy != "no" {
			args = append(args, fmt.Sprintf("--restart %s", shellQuote(req.RestartPolicy)))
		}
		if req.NetworkMode != "" && req.NetworkMode != "bridge" {
			args = append(args, fmt.Sprintf("--network %s", shellQuote(req.NetworkMode)))
		}
		if req.CPULimit > 0 {
			args = append(args, fmt.Sprintf("--cpus %g", req.CPULimit))
		}
		if req.MemoryLimitMB > 0 {
			args = append(args, fmt.Sprintf("--memory %dm", req.MemoryLimitMB))
		}
		for _, p := range req.PortBindings {
			p = strings.TrimSpace(p)
			if p != "" {
				args = append(args, fmt.Sprintf("-p %s", shellQuote(p)))
			}
		}
		for _, v := range req.VolumeBindings {
			v = strings.TrimSpace(v)
			if v != "" {
				args = append(args, fmt.Sprintf("-v %s", shellQuote(v)))
			}
		}
		for _, e := range req.EnvVars {
			e = strings.TrimSpace(e)
			if e != "" {
				args = append(args, fmt.Sprintf("-e %s", shellQuote(e)))
			}
		}

		if req.Visibility != "" {
			args = append(args, fmt.Sprintf("--label %s", shellQuote("hephaestus.visibility="+req.Visibility)))
		}
		if req.UserID != nil {
			args = append(args, fmt.Sprintf("--label %s", shellQuote(fmt.Sprintf("hephaestus.creator_id=%d", *req.UserID))))
		}
		if req.OwnerUsername != "" {
			args = append(args, fmt.Sprintf("--label %s", shellQuote("hephaestus.creator_username="+req.OwnerUsername)))
		}

		args = append(args, shellQuote(req.Image))
		for _, part := range cmdParts {
			args = append(args, shellQuote(part))
		}

		logFn("create", "info", fmt.Sprintf("Creating and starting container '%s' on remote host...", req.Name))
		stdout, stderr, err := s.runRemoteDockerCommand(ctx, conn, strings.Join(args, " "))
		if err != nil {
			logFn("create", "error", fmt.Sprintf("Deployment failed: %v (stderr: %s)", err, stderr))
			return "", fmt.Errorf("deploy container failed: %w (stderr: %s)", err, stderr)
		}
		// A container that was created but exits immediately still returns success above;
		// surface its exit code and last log lines so the panel does not look healthy.
		if req.StartAfter == nil || *req.StartAfter {
			if details := s.remoteContainerExitDetails(ctx, conn, req.Name, containerNameOrID(stdout, req.Name)); details != "" {
				logFn("start", "error", details)
				return strings.TrimSpace(stdout), errors.New(details)
			}
		}
		containerID := strings.TrimSpace(stdout)
		_ = s.dockerRepo.SaveContainerMetadata(ctx, domain.ContainerMetadata{
			ConnectionID:  conn.ID,
			ContainerID:   containerID,
			ContainerName: req.Name,
			UserID:        req.UserID,
			Username:      req.OwnerUsername,
			Visibility:    req.Visibility,
		})
		logFn("create", "success", fmt.Sprintf("Container started successfully! Container ID: %s", containerID))
		return containerID, nil
	}

	// -------------------------------------------------------------
	// Local Docker Socket Deployment
	// -------------------------------------------------------------
	logFn("connect", "info", fmt.Sprintf("Connecting to Docker socket '%s'...", conn.SocketPath))
	client, baseURL := s.getLocalStreamingHTTPClient(conn)

	// Step 1: Check if image exists locally in Docker Engine
	inspectURL := fmt.Sprintf("%s/v1.43/images/%s/json", baseURL, url.PathEscape(req.Image))
	inspectReq, err := http.NewRequestWithContext(ctx, "GET", inspectURL, nil)
	imageExists := false
	if err == nil {
		inspectResp, inspectErr := client.Do(inspectReq)
		if inspectErr == nil {
			if inspectResp.StatusCode == http.StatusOK {
				imageExists = true
			}
			inspectResp.Body.Close()
		}
	}

	// Step 2: If image does not exist, pull image with streaming logs
	if !imageExists {
		logFn("pull", "info", fmt.Sprintf("Image '%s' not found locally. Initiating Docker pull from registry...", req.Image))
		pullURL := fmt.Sprintf("%s/v1.43/images/create?fromImage=%s", baseURL, url.QueryEscape(req.Image))
		pullReq, err := http.NewRequestWithContext(ctx, "POST", pullURL, nil)
		if err != nil {
			logFn("pull", "error", fmt.Sprintf("Failed to construct pull request: %v", err))
			return "", err
		}

		pullResp, err := client.Do(pullReq)
		if err != nil {
			logFn("pull", "error", fmt.Sprintf("Failed to contact Docker registry: %v", err))
			return "", fmt.Errorf("failed to pull image: %w", err)
		}
		defer pullResp.Body.Close()

		if pullResp.StatusCode >= 400 {
			errBytes, _ := io.ReadAll(pullResp.Body)
			logFn("pull", "error", fmt.Sprintf("Registry returned HTTP %d: %s", pullResp.StatusCode, string(errBytes)))
			return "", fmt.Errorf("docker pull returned %d: %s", pullResp.StatusCode, string(errBytes))
		}

		decoder := json.NewDecoder(pullResp.Body)
		type pullItem struct {
			Status   string `json:"status"`
			ID       string `json:"id"`
			Progress string `json:"progress"`
			Error    string `json:"error"`
		}

		lastLogTime := time.Now()
		for decoder.More() {
			var item pullItem
			if err := decoder.Decode(&item); err == nil {
				if item.Error != "" {
					logFn("pull", "error", item.Error)
					return "", fmt.Errorf("image pull failed: %s", item.Error)
				}
				line := item.Status
				if item.ID != "" {
					line = fmt.Sprintf("[%s] %s", item.ID, item.Status)
				}
				if item.Progress != "" {
					line += " " + item.Progress
				}
				if time.Since(lastLogTime) > 300*time.Millisecond || item.Progress == "" {
					logFn("pull", "progress", line)
					lastLogTime = time.Now()
				}
			}
		}
		logFn("pull", "success", fmt.Sprintf("Image '%s' downloaded and verified successfully.", req.Image))
	} else {
		logFn("pull", "success", fmt.Sprintf("Image '%s' is already present locally in Docker cache.", req.Image))
	}

	// Step 3: Remove existing container with same name if already stopped or exists
	if req.Name != "" {
		rmURL := fmt.Sprintf("%s/v1.43/containers/%s?force=true&v=true", baseURL, url.PathEscape(req.Name))
		rmReq, _ := http.NewRequestWithContext(ctx, "DELETE", rmURL, nil)
		if rmResp, err := client.Do(rmReq); err == nil {
			if rmResp.StatusCode == http.StatusOK || rmResp.StatusCode == http.StatusNoContent {
				logFn("clean", "info", fmt.Sprintf("Removed existing container with name '%s'", req.Name))
			}
			rmResp.Body.Close()
		}
	}

	// Step 4: Create container
	logFn("create", "info", fmt.Sprintf("Configuring and creating container '%s'...", req.Name))
	createURL := fmt.Sprintf("%s/v1.43/containers/create", baseURL)
	if req.Name != "" {
		createURL += fmt.Sprintf("?name=%s", url.QueryEscape(req.Name))
	}

	exposedPorts := make(map[string]struct{})
	portMap := make(map[string][]map[string]string)
	for _, p := range req.PortBindings {
		parts := strings.Split(p, ":")
		if len(parts) == 2 {
			hostPort := parts[0]
			containerPort := parts[1]
			if !strings.Contains(containerPort, "/") {
				containerPort += "/tcp"
			}
			exposedPorts[containerPort] = struct{}{}
			portMap[containerPort] = []map[string]string{{"HostPort": hostPort}}
		}
	}

	restartPolicyName := req.RestartPolicy
	if restartPolicyName == "" {
		restartPolicyName = "unless-stopped"
	}

	hostConfig := map[string]interface{}{
		"Binds":        req.VolumeBindings,
		"PortBindings": portMap,
		"RestartPolicy": map[string]string{
			"Name": restartPolicyName,
		},
	}
	if req.NetworkMode != "" && req.NetworkMode != "bridge" {
		hostConfig["NetworkMode"] = req.NetworkMode
	}
	if req.CPULimit > 0 {
		hostConfig["NanoCpus"] = int64(req.CPULimit * 1e9)
	}
	if req.MemoryLimitMB > 0 {
		hostConfig["Memory"] = req.MemoryLimitMB * 1024 * 1024
	}

	labelsMap := map[string]string{
		"hephaestus.visibility": req.Visibility,
	}
	if req.UserID != nil {
		labelsMap["hephaestus.creator_id"] = fmt.Sprintf("%d", *req.UserID)
	}
	if req.OwnerUsername != "" {
		labelsMap["hephaestus.creator_username"] = req.OwnerUsername
	}

	payload := map[string]interface{}{
		"Image":        req.Image,
		"ExposedPorts": exposedPorts,
		"Env":          req.EnvVars,
		"HostConfig":   hostConfig,
		"Labels":       labelsMap,
	}
	if len(cmdParts) > 0 {
		payload["Cmd"] = cmdParts
	}

	bodyJSON, _ := json.Marshal(payload)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", createURL, bytes.NewBuffer(bodyJSON))
	if err != nil {
		logFn("create", "error", fmt.Sprintf("Failed to build container create payload: %v", err))
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(httpReq)
	if err != nil {
		logFn("create", "error", fmt.Sprintf("Docker daemon error on create: %v", err))
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		errBody, _ := io.ReadAll(resp.Body)
		logFn("create", "error", fmt.Sprintf("Failed to create container (%d): %s", resp.StatusCode, string(errBody)))
		return "", fmt.Errorf("failed to create container (%d): %s", resp.StatusCode, string(errBody))
	}

	var result struct {
		ID       string   `json:"Id"`
		Warnings []string `json:"Warnings"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}

	if result.ID == "" {
		return "", errors.New("container created but no container ID returned")
	}

	// Persist metadata
	_ = s.dockerRepo.SaveContainerMetadata(ctx, domain.ContainerMetadata{
		ConnectionID:  conn.ID,
		ContainerID:   result.ID,
		ContainerName: req.Name,
		UserID:        req.UserID,
		Username:      req.OwnerUsername,
		Visibility:    req.Visibility,
	})

	logFn("create", "success", fmt.Sprintf("Container created successfully! ID: %s", result.ID[:12]))

	// Step 5: Automatically start container
	if req.StartAfter == nil || *req.StartAfter {
		logFn("start", "info", fmt.Sprintf("Starting container '%s'...", req.Name))
		startURL := fmt.Sprintf("%s/v1.43/containers/%s/start", baseURL, result.ID)
		startReq, _ := http.NewRequestWithContext(ctx, "POST", startURL, nil)
		startResp, err := client.Do(startReq)
		if err != nil {
			logFn("start", "error", fmt.Sprintf("Failed to start container: %v", err))
			return result.ID, fmt.Errorf("container created but failed to start: %w", err)
		}
		defer startResp.Body.Close()

		if startResp.StatusCode >= 400 {
			errBody, _ := io.ReadAll(startResp.Body)
			logFn("start", "error", fmt.Sprintf("Start error (%d): %s", startResp.StatusCode, string(errBody)))
			return result.ID, fmt.Errorf("container created but start failed (%d): %s", startResp.StatusCode, string(errBody))
		}
		// Docker accepts `start` for a container that dies instantly (bad command, missing
		// dependency). Report the exit code and tail of its log instead of success.
		if details := s.localContainerExitDetails(ctx, client, baseURL, result.ID); details != "" {
			logFn("start", "error", details)
			return result.ID, errors.New(details)
		}
		logFn("start", "success", fmt.Sprintf("Container '%s' is now running healthy!", req.Name))
	}

	return result.ID, nil
}

// -------------------------------------------------------------
// Container Inspection & Edit
// -------------------------------------------------------------

type dockerRawInspect struct {
	ID     string `json:"Id"`
	Name   string `json:"Name"`
	Config struct {
		Image string   `json:"Image"`
		Cmd   []string `json:"Cmd"`
		Env   []string `json:"Env"`
	} `json:"Config"`
	State struct {
		Status  string `json:"Status"`
		Running bool   `json:"Running"`
	} `json:"State"`
	HostConfig struct {
		Binds        []string `json:"Binds"`
		PortBindings map[string][]struct {
			HostPort string `json:"HostPort"`
		} `json:"PortBindings"`
		RestartPolicy struct {
			Name string `json:"Name"`
		} `json:"RestartPolicy"`
		NetworkMode string `json:"NetworkMode"`
		NanoCPUs    int64  `json:"NanoCpus"`
		Memory      int64  `json:"Memory"`
	} `json:"HostConfig"`
}

func parseInspectDetails(raw dockerRawInspect) domain.ContainerInspectDetails {
	details := domain.ContainerInspectDetails{
		ID:            raw.ID,
		Name:          strings.TrimPrefix(raw.Name, "/"),
		Image:         raw.Config.Image,
		Command:       strings.Join(raw.Config.Cmd, " "),
		State:         raw.State.Status,
		IsRunning:     raw.State.Running,
		RestartPolicy: raw.HostConfig.RestartPolicy.Name,
		NetworkMode:   raw.HostConfig.NetworkMode,
		Ports:         make([]domain.DockerPortMapping, 0),
		Volumes:       make([]domain.DockerVolumeMapping, 0),
		Env:           make([]domain.DockerEnvMapping, 0),
	}

	if raw.HostConfig.NanoCPUs > 0 {
		details.CPULimit = float64(raw.HostConfig.NanoCPUs) / 1e9
	}
	if raw.HostConfig.Memory > 0 {
		details.MemoryLimitMB = raw.HostConfig.Memory / (1024 * 1024)
	}

	for containerPortProto, bindings := range raw.HostConfig.PortBindings {
		parts := strings.Split(containerPortProto, "/")
		port := parts[0]
		proto := "tcp"
		if len(parts) > 1 {
			proto = parts[1]
		}
		for _, b := range bindings {
			details.Ports = append(details.Ports, domain.DockerPortMapping{
				HostPort:      b.HostPort,
				ContainerPort: port,
				Protocol:      proto,
			})
		}
	}

	for _, bind := range raw.HostConfig.Binds {
		parts := strings.Split(bind, ":")
		if len(parts) >= 2 {
			ro := false
			if len(parts) >= 3 && parts[2] == "ro" {
				ro = true
			}
			details.Volumes = append(details.Volumes, domain.DockerVolumeMapping{
				HostPath:      parts[0],
				ContainerPath: parts[1],
				ReadOnly:      ro,
			})
		}
	}

	for _, e := range raw.Config.Env {
		parts := strings.SplitN(e, "=", 2)
		if len(parts) == 2 {
			details.Env = append(details.Env, domain.DockerEnvMapping{
				Key:   parts[0],
				Value: parts[1],
			})
		}
	}

	return details
}

func (s *DockerService) InspectContainer(ctx context.Context, connectionID, containerID string) (*domain.ContainerInspectDetails, error) {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return nil, err
	}
	if err := checkDockerRef("container", containerID); err != nil {
		return nil, err
	}

	var raw dockerRawInspect

	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		stdout, stderr, err := s.runRemoteDockerCommand(ctx, conn, fmt.Sprintf("inspect %s", shellQuote(containerID)))
		if err != nil {
			return nil, fmt.Errorf("docker inspect failed: %w (stderr: %s)", err, stderr)
		}
		var raws []dockerRawInspect
		if err := json.Unmarshal([]byte(stdout), &raws); err == nil && len(raws) > 0 {
			raw = raws[0]
		} else if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
			return nil, fmt.Errorf("failed to parse inspect json: %w", err)
		}
	} else {
		client, baseURL := s.getLocalHTTPClient(conn)
		url := fmt.Sprintf("%s/v1.43/containers/%s/json", baseURL, url.PathEscape(containerID))
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return nil, err
		}

		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			return nil, fmt.Errorf("failed to inspect container (%d): %s", resp.StatusCode, string(body))
		}

		if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
			return nil, fmt.Errorf("failed to decode inspect json: %w", err)
		}
	}

	details := parseInspectDetails(raw)
	return &details, nil
}

func (s *DockerService) EditContainer(ctx context.Context, connectionID, containerID string, req domain.DeployContainerRequest) (string, error) {
	req.Normalize()

	// 1. Inspect existing container
	details, err := s.InspectContainer(ctx, connectionID, containerID)
	if err != nil {
		return "", fmt.Errorf("failed to inspect container: %w", err)
	}

	// 2. Strict check: Container must be stopped before editing!
	if details.IsRunning || strings.EqualFold(details.State, "running") {
		return "", errors.New("container is currently running; stop the container before editing")
	}

	// Fallback to existing values if not provided
	if req.Name == "" {
		req.Name = details.Name
	}
	if req.Image == "" {
		req.Image = details.Image
	}
	if req.NetworkMode == "" {
		req.NetworkMode = details.NetworkMode
	}

	// 3. Remove old stopped container (with force: false because it must already be stopped)
	if err := s.RemoveContainer(ctx, connectionID, containerID, false); err != nil {
		return "", fmt.Errorf("failed to remove existing stopped container before updating: %w", err)
	}

	// 4. Deploy replacement container with updated configuration
	newID, err := s.DeployContainer(ctx, connectionID, req)
	if err != nil {
		return "", fmt.Errorf("failed to deploy updated container: %w", err)
	}

	return newID, nil
}

// -------------------------------------------------------------
// System Info & Connectivity Test
// -------------------------------------------------------------

func (s *DockerService) TestConnection(ctx context.Context, conn *domain.DockerConnection) (bool, string, *domain.DockerSystemInfo) {
	if conn == nil {
		return false, "Connection is nil", nil
	}

	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		remoteHost, err := s.resolveRemoteHost(ctx, conn)
		if err != nil {
			return false, err.Error(), nil
		}

		ok, msg := s.sshService.TestConnection(remoteHost)
		if !ok {
			return false, fmt.Sprintf("SSH connection failed: %s", msg), nil
		}

		stdout, _, err := s.runRemoteDockerCommand(ctx, conn, "info --format '{{json .}}'")
		if err != nil {
			return false, fmt.Sprintf("Docker is not accessible or not running on remote host: %v", err), nil
		}

		var rawInfo struct {
			ServerVersion     string `json:"ServerVersion"`
			Containers        int    `json:"Containers"`
			ContainersRunning int    `json:"ContainersRunning"`
			ContainersPaused  int    `json:"ContainersPaused"`
			ContainersStopped int    `json:"ContainersStopped"`
			Images            int    `json:"Images"`
			OperatingSystem   string `json:"OperatingSystem"`
			OSType            string `json:"OSType"`
			Architecture      string `json:"Architecture"`
			NCPU              int    `json:"NCPU"`
			MemTotal          uint64 `json:"MemTotal"`
		}
		_ = json.Unmarshal([]byte(strings.TrimSpace(stdout)), &rawInfo)

		info := &domain.DockerSystemInfo{
			ServerVersion:     rawInfo.ServerVersion,
			Containers:        rawInfo.Containers,
			ContainersRunning: rawInfo.ContainersRunning,
			ContainersPaused:  rawInfo.ContainersPaused,
			ContainersStopped: rawInfo.ContainersStopped,
			Images:            rawInfo.Images,
			OperatingSystem:   rawInfo.OperatingSystem,
			OSType:            rawInfo.OSType,
			Architecture:      rawInfo.Architecture,
			NCPU:              rawInfo.NCPU,
			MemTotalMB:        float64(rawInfo.MemTotal) / (1024 * 1024),
		}

		return true, "Successfully connected to remote Docker daemon via SSH!", info
	}

	// Local Socket / TCP
	client, baseURL := s.getLocalHTTPClient(conn)
	url := fmt.Sprintf("%s/v1.43/info", baseURL)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return false, err.Error(), nil
	}

	resp, err := client.Do(req)
	if err != nil {
		return false, fmt.Sprintf("Cannot connect to Docker daemon (%s): %v", conn.SocketPath, err), nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false, fmt.Sprintf("Docker returned HTTP %d", resp.StatusCode), nil
	}

	var rawInfo struct {
		ServerVersion     string `json:"ServerVersion"`
		Containers        int    `json:"Containers"`
		ContainersRunning int    `json:"ContainersRunning"`
		ContainersPaused  int    `json:"ContainersPaused"`
		ContainersStopped int    `json:"ContainersStopped"`
		Images            int    `json:"Images"`
		OperatingSystem   string `json:"OperatingSystem"`
		OSType            string `json:"OSType"`
		Architecture      string `json:"Architecture"`
		NCPU              int    `json:"NCPU"`
		MemTotal          uint64 `json:"MemTotal"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&rawInfo)

	info := &domain.DockerSystemInfo{
		ServerVersion:     rawInfo.ServerVersion,
		Containers:        rawInfo.Containers,
		ContainersRunning: rawInfo.ContainersRunning,
		ContainersPaused:  rawInfo.ContainersPaused,
		ContainersStopped: rawInfo.ContainersStopped,
		Images:            rawInfo.Images,
		OperatingSystem:   rawInfo.OperatingSystem,
		OSType:            rawInfo.OSType,
		Architecture:      rawInfo.Architecture,
		NCPU:              rawInfo.NCPU,
		MemTotalMB:        float64(rawInfo.MemTotal) / (1024 * 1024),
	}

	return true, "Successfully connected to local Docker daemon socket!", info
}

func (s *DockerService) GetSystemInfo(ctx context.Context, connectionID string) (*domain.DockerSystemInfo, error) {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return nil, err
	}

	ok, msg, info := s.TestConnection(ctx, conn)
	if !ok {
		return nil, errors.New(msg)
	}
	return info, nil
}

// -------------------------------------------------------------
// Internal HTTP Helpers
// -------------------------------------------------------------

func (s *DockerService) getLocalHTTPClientWithTimeout(conn *domain.DockerConnection, timeout time.Duration) (*http.Client, string) {
	socketPath := conn.SocketPath
	if socketPath == "" {
		socketPath = "/var/run/docker.sock"
	}

	if conn.HostType == "tcp" && conn.TcpURL != "" {
		return &http.Client{Timeout: timeout}, strings.TrimRight(conn.TcpURL, "/")
	}

	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socketPath)
		},
		DisableCompression: true,
	}

	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
	}, "http://localhost"
}

func (s *DockerService) getLocalHTTPClient(conn *domain.DockerConnection) (*http.Client, string) {
	return s.getLocalHTTPClientWithTimeout(conn, 30*time.Second)
}

func (s *DockerService) getLocalStreamingHTTPClient(conn *domain.DockerConnection) (*http.Client, string) {
	return s.getLocalHTTPClientWithTimeout(conn, 0)
}

func (s *DockerService) doLocalPost(ctx context.Context, conn *domain.DockerConnection, endpoint string, body io.Reader) error {
	client, baseURL := s.getLocalHTTPClient(conn)
	url := fmt.Sprintf("%s%s", baseURL, endpoint)

	req, err := http.NewRequestWithContext(ctx, "POST", url, body)
	if err != nil {
		return err
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("action returned HTTP %d: %s", resp.StatusCode, string(raw))
	}
	return nil
}

func cleanDockerLogStream(raw []byte) string {
	if len(raw) < 8 {
		return string(raw)
	}

	// Validate if first 8 bytes match Docker's multiplexed stream header:
	// Byte 0: stream type (0=stdin, 1=stdout, 2=stderr)
	// Bytes 1-3: must be 0x00, 0x00, 0x00
	if raw[0] > 2 || raw[1] != 0 || raw[2] != 0 || raw[3] != 0 {
		return string(raw)
	}

	var buf strings.Builder
	r := bytes.NewReader(raw)
	header := make([]byte, 8)

	for {
		_, err := io.ReadFull(r, header)
		if err != nil {
			break
		}

		// Verify frame header consistency
		if header[0] > 2 || header[1] != 0 || header[2] != 0 || header[3] != 0 {
			// Not a valid multiplexed frame header; dump remainder of stream
			buf.Write(header)
			_, _ = io.Copy(&buf, r)
			break
		}

		frameSize := int(header[4])<<24 | int(header[5])<<16 | int(header[6])<<8 | int(header[7])
		if frameSize <= 0 || frameSize > len(raw) {
			continue
		}

		frame := make([]byte, frameSize)
		n, err := io.ReadFull(r, frame)
		if n > 0 {
			buf.Write(frame[:n])
		}
		if err != nil {
			break
		}
	}

	if buf.Len() == 0 && len(raw) > 0 {
		return string(raw)
	}
	return buf.String()
}

func parsePortsString(portsStr string) []domain.DockerContainerPort {
	var list []domain.DockerContainerPort
	if portsStr == "" {
		return list
	}

	parts := strings.Split(portsStr, ", ")
	for _, p := range parts {
		// Example: 0.0.0.0:80->80/tcp
		if strings.Contains(p, "->") {
			sub := strings.Split(p, "->")
			hostSide := sub[0]
			containerSide := sub[1]

			pubPort := 0
			ip := ""
			if strings.Contains(hostSide, ":") {
				hParts := strings.Split(hostSide, ":")
				ip = hParts[0]
				pubPort, _ = strconv.Atoi(hParts[1])
			}

			privPort := 0
			portType := "tcp"
			if strings.Contains(containerSide, "/") {
				cParts := strings.Split(containerSide, "/")
				privPort, _ = strconv.Atoi(cParts[0])
				portType = cParts[1]
			}

			list = append(list, domain.DockerContainerPort{
				IP:          ip,
				PublicPort:  pubPort,
				PrivatePort: privPort,
				Type:        portType,
			})
		}
	}
	return list
}

func parseImageSize(sizeStr string) (int64, float64) {
	s := strings.TrimSpace(strings.ToUpper(sizeStr))
	if s == "" || s == "-" || s == "N/A" {
		return 0, 0
	}

	// Remove possible commas or quotes
	s = strings.ReplaceAll(s, ",", "")

	var multiplier float64 = 1
	var numStr string

	if strings.HasSuffix(s, "TIB") || strings.HasSuffix(s, "TB") {
		multiplier = 1024 * 1024 * 1024 * 1024
		numStr = strings.TrimSuffix(strings.TrimSuffix(s, "TIB"), "TB")
	} else if strings.HasSuffix(s, "GIB") || strings.HasSuffix(s, "GB") {
		multiplier = 1024 * 1024 * 1024
		numStr = strings.TrimSuffix(strings.TrimSuffix(s, "GIB"), "GB")
	} else if strings.HasSuffix(s, "MIB") || strings.HasSuffix(s, "MB") {
		multiplier = 1024 * 1024
		numStr = strings.TrimSuffix(strings.TrimSuffix(s, "MIB"), "MB")
	} else if strings.HasSuffix(s, "KIB") || strings.HasSuffix(s, "KB") {
		multiplier = 1024
		numStr = strings.TrimSuffix(strings.TrimSuffix(s, "KIB"), "KB")
	} else if strings.HasSuffix(s, "B") {
		multiplier = 1
		numStr = strings.TrimSuffix(s, "B")
	} else {
		numStr = s
	}

	numStr = strings.TrimSpace(numStr)
	val, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return 0, 0
	}

	totalBytes := int64(val * multiplier)
	totalMB := float64(totalBytes) / (1024 * 1024)
	return totalBytes, totalMB
}

func parseDockerTime(timeStr string) int64 {
	timeStr = strings.TrimSpace(timeStr)
	if timeStr == "" || timeStr == "-" || timeStr == "N/A" {
		return 0
	}
	layouts := []string{
		"2006-01-02 15:04:05 -0700 MST",
		"2006-01-02 15:04:05 -0700 -0700",
		"2006-01-02 15:04:05.999999999 -0700 MST",
		"2006-01-02 15:04:05",
		time.RFC3339,
		time.RFC3339Nano,
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, timeStr); err == nil {
			return t.Unix()
		}
	}
	if parts := strings.Split(timeStr, " "); len(parts) >= 2 {
		datePart := parts[0] + " " + parts[1]
		if t, err := time.Parse("2006-01-02 15:04:05", datePart); err == nil {
			return t.Unix()
		}
	}
	return 0
}

// -------------------------------------------------------------
// Networks Management (List, Create, Remove)
// -------------------------------------------------------------

type rawDockerNetwork struct {
	ID         string `json:"Id"`
	Name       string `json:"Name"`
	Created    string `json:"Created"`
	Scope      string `json:"Scope"`
	Driver     string `json:"Driver"`
	EnableIPv6 bool   `json:"EnableIPv6"`
	IPAM       struct {
		Config []struct {
			Subnet  string `json:"Subnet"`
			Gateway string `json:"Gateway"`
		} `json:"Config"`
	} `json:"IPAM"`
	Internal   bool `json:"Internal"`
	Containers map[string]struct {
		Name        string `json:"Name"`
		IPv4Address string `json:"IPv4Address"`
	} `json:"Containers"`
}

func (s *DockerService) ListNetworks(ctx context.Context, connectionID string) ([]domain.DockerNetwork, error) {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return nil, err
	}

	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		// First try inspect for rich subnet, gateway, containers info
		stdout, _, err := s.runRemoteDockerCommand(ctx, conn, `network inspect $(docker network ls -q 2>/dev/null) 2>/dev/null || true`)
		if err == nil && strings.TrimSpace(stdout) != "" && strings.HasPrefix(strings.TrimSpace(stdout), "[") {
			var rawList []rawDockerNetwork
			if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &rawList); err == nil && len(rawList) > 0 {
				networks := make([]domain.DockerNetwork, 0, len(rawList))
				for _, r := range rawList {
					subnet := ""
					gateway := ""
					if len(r.IPAM.Config) > 0 {
						subnet = r.IPAM.Config[0].Subnet
						gateway = r.IPAM.Config[0].Gateway
					}
					contMap := make(map[string]string)
					for cId, cInfo := range r.Containers {
						cName := cInfo.Name
						if cName == "" {
							cName = cId
							if len(cName) > 12 {
								cName = cName[:12]
							}
						}
						contMap[cName] = cInfo.IPv4Address
					}

					networks = append(networks, domain.DockerNetwork{
						ID:              r.ID,
						Name:            r.Name,
						Driver:          r.Driver,
						Scope:           r.Scope,
						Subnet:          subnet,
						Gateway:         gateway,
						Internal:        r.Internal,
						EnableIPv6:      r.EnableIPv6,
						ContainersCount: len(r.Containers),
						Containers:      contMap,
						Created:         r.Created,
					})
				}
				return networks, nil
			}
		}

		// Fallback to basic network ls --format '{{json .}}'
		stdoutLs, _, errLs := s.runRemoteDockerCommand(ctx, conn, "network ls --no-trunc --format '{{json .}}'")
		if errLs != nil {
			return nil, fmt.Errorf("failed to list networks via ssh: %w", errLs)
		}

		var networks []domain.DockerNetwork
		scanner := bufio.NewScanner(strings.NewReader(stdoutLs))
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			var item struct {
				ID        string `json:"ID"`
				Name      string `json:"Name"`
				Driver    string `json:"Driver"`
				Scope     string `json:"Scope"`
				Internal  string `json:"Internal"`
				IPv6      string `json:"IPv6"`
				CreatedAt string `json:"CreatedAt"`
			}
			if err := json.Unmarshal([]byte(line), &item); err == nil {
				isInternal := strings.EqualFold(item.Internal, "true")
				isIPv6 := strings.EqualFold(item.IPv6, "true")
				networks = append(networks, domain.DockerNetwork{
					ID:         item.ID,
					Name:       item.Name,
					Driver:     item.Driver,
					Scope:      item.Scope,
					Internal:   isInternal,
					EnableIPv6: isIPv6,
					Created:    item.CreatedAt,
				})
			}
		}
		return networks, nil
	}

	client, baseURL := s.getLocalHTTPClient(conn)
	url := fmt.Sprintf("%s/v1.43/networks", baseURL)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var rawList []rawDockerNetwork
	if err := json.NewDecoder(resp.Body).Decode(&rawList); err != nil {
		return nil, err
	}

	networks := make([]domain.DockerNetwork, 0, len(rawList))
	for _, r := range rawList {
		subnet := ""
		gateway := ""
		if len(r.IPAM.Config) > 0 {
			subnet = r.IPAM.Config[0].Subnet
			gateway = r.IPAM.Config[0].Gateway
		}
		contMap := make(map[string]string)
		for cId, cInfo := range r.Containers {
			cName := cInfo.Name
			if cName == "" {
				cName = cId
				if len(cName) > 12 {
					cName = cName[:12]
				}
			}
			contMap[cName] = cInfo.IPv4Address
		}

		networks = append(networks, domain.DockerNetwork{
			ID:              r.ID,
			Name:            r.Name,
			Driver:          r.Driver,
			Scope:           r.Scope,
			Subnet:          subnet,
			Gateway:         gateway,
			Internal:        r.Internal,
			EnableIPv6:      r.EnableIPv6,
			ContainersCount: len(r.Containers),
			Containers:      contMap,
			Created:         r.Created,
		})
	}
	return networks, nil
}

func (s *DockerService) CreateNetwork(ctx context.Context, connectionID string, req domain.CreateNetworkRequest) error {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return err
	}

	if req.Name == "" {
		return errors.New("network name is required")
	}
	if req.Driver == "" {
		req.Driver = "bridge"
	}

	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		var args []string
		args = append(args, "network", "create", "--driver", shellQuote(req.Driver))
		if req.Subnet != "" {
			args = append(args, "--subnet", shellQuote(req.Subnet))
		}
		if req.Gateway != "" {
			args = append(args, "--gateway", shellQuote(req.Gateway))
		}
		if req.Internal {
			args = append(args, "--internal")
		}
		if req.EnableIPv6 {
			args = append(args, "--ipv6")
		}
		args = append(args, shellQuote(req.Name))

		_, _, err := s.runRemoteDockerCommand(ctx, conn, strings.Join(args, " "))
		return err
	}

	client, baseURL := s.getLocalHTTPClient(conn)
	url := fmt.Sprintf("%s/v1.43/networks/create", baseURL)

	payload := map[string]interface{}{
		"Name":       req.Name,
		"Driver":     req.Driver,
		"Internal":   req.Internal,
		"EnableIPv6": req.EnableIPv6,
	}

	if req.Subnet != "" || req.Gateway != "" {
		ipamCfg := map[string]string{}
		if req.Subnet != "" {
			ipamCfg["Subnet"] = req.Subnet
		}
		if req.Gateway != "" {
			ipamCfg["Gateway"] = req.Gateway
		}
		payload["IPAM"] = map[string]interface{}{
			"Config": []map[string]string{ipamCfg},
		}
	}

	bodyBytes, _ := json.Marshal(payload)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyBytes))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("failed to create network (%d): %s", resp.StatusCode, string(respBody))
	}
	return nil
}

func (s *DockerService) RemoveNetwork(ctx context.Context, connectionID, networkID string) error {
	conn, err := s.resolveConnection(ctx, connectionID)
	if err != nil {
		return err
	}

	if err := checkDockerRef("network", networkID); err != nil {
		return err
	}
	if networkID == "" {
		return errors.New("network ID or Name is required")
	}

	// Protect default networks
	if networkID == "bridge" || networkID == "host" || networkID == "none" {
		return errors.New("cannot remove default system network (" + networkID + ")")
	}

	if conn.HostType == "ssh" || conn.RemoteHostID != nil {
		_, _, err := s.runRemoteDockerCommand(ctx, conn, fmt.Sprintf("network rm %s", shellQuote(networkID)))
		return err
	}

	client, baseURL := s.getLocalHTTPClient(conn)
	url := fmt.Sprintf("%s/v1.43/networks/%s", baseURL, url.PathEscape(networkID))
	req, err := http.NewRequestWithContext(ctx, "DELETE", url, nil)
	if err != nil {
		return err
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("failed to remove network (%d): %s", resp.StatusCode, string(body))
	}
	return nil
}

// containerNameOrID prefers the ID printed by `docker run -d`, falling back to the requested name.
func containerNameOrID(stdout, name string) string {
	if trimmed := strings.TrimSpace(stdout); trimmed != "" {
		return trimmed
	}
	return strings.TrimSpace(name)
}

// logTail keeps Docker's multiplexed log payload readable: drop stream headers, control
// bytes and colour escapes so the panel shows the last useful lines.
func logTail(raw []byte, maxLines int) string {
	cleaned := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || (r >= 32 && r != 127) {
			return r
		}
		return -1
	}, string(raw))
	lines := strings.Split(strings.TrimSpace(cleaned), "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// localContainerExitDetails reports why a just-started container is not running, or "" when healthy.
func (s *DockerService) localContainerExitDetails(ctx context.Context, client *http.Client, baseURL, containerID string) string {
	// Give init failures a moment to surface before declaring success.
	time.Sleep(1200 * time.Millisecond)

	inspectURL := fmt.Sprintf("%s/v1.43/containers/%s/json", baseURL, url.PathEscape(containerID))
	req, err := http.NewRequestWithContext(ctx, "GET", inspectURL, nil)
	if err != nil {
		return ""
	}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	var state struct {
		State struct {
			Status       string `json:"Status"`
			Running      bool   `json:"Running"`
			Restarting   bool   `json:"Restarting"`
			ExitCode     int    `json:"ExitCode"`
			Error        string `json:"Error"`
			RestartCount int    `json:"RestartCount"`
		} `json:"State"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&state); err != nil {
		return ""
	}
	st := state.State
	if st.Running && !st.Restarting {
		return ""
	}

	tail := ""
	logURL := fmt.Sprintf("%s/v1.43/containers/%s/logs?stdout=1&stderr=1&tail=8", baseURL, url.PathEscape(containerID))
	if logReq, err := http.NewRequestWithContext(ctx, "GET", logURL, nil); err == nil {
		if logResp, err := client.Do(logReq); err == nil {
			body, _ := io.ReadAll(io.LimitReader(logResp.Body, 16*1024))
			logResp.Body.Close()
			tail = logTail(body, 8)
		}
	}

	reason := fmt.Sprintf("Container is not running (status=%s exitCode=%d restarts=%d)", st.Status, st.ExitCode, st.RestartCount)
	if st.Error != "" {
		reason += ": " + st.Error
	}
	if st.Restarting || st.RestartCount > 0 {
		reason += " — it is crash-looping, check the Command and required environment variables"
	}
	if tail != "" {
		reason += ". Last output: " + tail
	}
	return reason
}

// remoteContainerExitDetails is the SSH counterpart of localContainerExitDetails.
func (s *DockerService) remoteContainerExitDetails(ctx context.Context, conn *domain.DockerConnection, name, ref string) string {
	if ref == "" {
		return ""
	}
	time.Sleep(1200 * time.Millisecond)
	stdout, _, _ := s.runRemoteDockerCommand(ctx, conn, fmt.Sprintf("inspect -f '{{.State.Status}} {{.State.ExitCode}} {{.State.RestartCount}}' %s", shellQuote(ref)))
	fields := strings.Fields(stdout)
	if len(fields) == 0 || fields[0] == "running" {
		return ""
	}
	reason := fmt.Sprintf("Container is not running (status=%s", fields[0])
	if len(fields) >= 2 {
		reason += " exitCode=" + fields[1]
	}
	if len(fields) >= 3 {
		reason += " restarts=" + fields[2]
	}
	reason += ")"
	if logsOut, _, err := s.runRemoteDockerCommand(ctx, conn, fmt.Sprintf("logs --tail 8 %s", shellQuote(ref))); err == nil {
		if tail := logTail([]byte(logsOut), 8); tail != "" {
			reason += ". Last output: " + tail
		}
	}
	if name != "" {
		reason = fmt.Sprintf("Container '%s' failed: %s", name, reason)
	}
	return reason
}
