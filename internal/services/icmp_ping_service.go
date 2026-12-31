package services

import (
	"bytes"
	"context"
	"fmt"
	"math/rand/v2"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/logger"
	"go-hephaestus/internal/queue"
	"go-hephaestus/internal/repository"
)

type IcmpPingService struct {
	topologyRepo *repository.TopologyRepository
}

type PingResult struct {
	DeviceID  string
	IP        string
	Reachable bool
	LatencyMS *float64
	CheckedAt time.Time
}

func NewIcmpPingService(topologyRepo *repository.TopologyRepository) *IcmpPingService {
	s := &IcmpPingService{
		topologyRepo: topologyRepo,
	}

	wp := queue.GetWorkerPool()
	wp.RegisterHandler("icmp_ping_cycle", s.HandlePingCycleJob)

	return s
}

func (s *IcmpPingService) HandlePingCycleJob(ctx context.Context, job *domain.Job, updateProgress func(progress int, msg string)) error {
	devices, err := s.topologyRepo.ListDevices(ctx, nil)
	if err != nil {
		return err
	}

	if len(devices) == 0 {
		updateProgress(100, "No topology devices to ping")
		return nil
	}

	updateProgress(10, fmt.Sprintf("Pinging %d devices concurrently...", len(devices)))

	var wg sync.WaitGroup
	maxWorkers := config.GetConfig().GetServiceThreads().ICMPPing
	if maxWorkers <= 0 {
		maxWorkers = 20
	}
	semaphore := make(chan struct{}, maxWorkers)
	results := make([]domain.DevicePingResult, len(devices))

	for i, dev := range devices {
		wg.Add(1)
		go func(idx int, d domain.TopologyDevice) {
			defer wg.Done()
			semaphore <- struct{}{}
			defer func() { <-semaphore }()

			// Spread the sweep over the first second so a large inventory does
			// not fire every ICMP packet at the same instant.
			select {
			case <-time.After(time.Duration(rand.IntN(1000)) * time.Millisecond):
			case <-ctx.Done():
				return
			}

			reachable, latency := pingHost(ctx, d.IPAddress)
			results[idx] = domain.DevicePingResult{
				DeviceID:  d.ID,
				IP:        d.IPAddress,
				Reachable: reachable,
				LatencyMS: latency,
				CheckedAt: time.Now(),
			}
		}(i, dev)
	}

	wg.Wait()

	updateProgress(80, "Saving ping results to database...")
	onlineCount := 0
	for _, res := range results {
		if res.Reachable {
			onlineCount++
		}
	}
	_ = s.topologyRepo.SavePingResultsBatch(ctx, results)

	updateProgress(100, fmt.Sprintf("Ping cycle completed: %d/%d online", onlineCount, len(devices)))
	logger.Info("ICMP", fmt.Sprintf("Ping cycle completed: %d online, %d offline", onlineCount, len(devices)-onlineCount))
	return nil
}

func isSafeHostOrIP(target string) bool {
	t := strings.TrimSpace(target)
	if t == "" || strings.HasPrefix(t, "-") || strings.ContainsAny(t, ";&|`$>< \t\r\n'\"\\") {
		return false
	}
	return true
}

func pingHostWithDetails(ctx context.Context, ip string) (bool, *float64, int) {
	if !isSafeHostOrIP(ip) {
		return false, nil, 0
	}

	isIPv6 := strings.Contains(ip, ":")
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		if isIPv6 {
			cmd = exec.CommandContext(ctx, "ping", "-6", "-n", "1", "-w", "2000", ip)
		} else {
			cmd = exec.CommandContext(ctx, "ping", "-n", "1", "-w", "2000", ip)
		}
	} else {
		if isIPv6 {
			cmd = exec.CommandContext(ctx, "ping", "-6", "-c", "1", "-W", "1", ip)
		} else {
			cmd = exec.CommandContext(ctx, "ping", "-c", "1", "-W", "1", ip)
		}
	}

	var out bytes.Buffer
	var errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut

	_ = cmd.Run()
	output := out.String()
	if strings.TrimSpace(output) == "" && errOut.Len() > 0 {
		output = errOut.String()
	}

	// If Linux ping -6 returned nothing or failed, try ping6
	if isIPv6 && runtime.GOOS != "windows" && strings.TrimSpace(output) == "" {
		cmd6 := exec.CommandContext(ctx, "ping6", "-c", "1", "-W", "2", ip)
		var out6 bytes.Buffer
		cmd6.Stdout = &out6
		if err := cmd6.Run(); err == nil {
			output = out6.String()
		}
	}

	reachable := false
	var latency *float64
	ttl := 0

	// Parse latency (e.g. "time=12.4 ms" or "time<1ms" or "time=12ms")
	re := regexp.MustCompile(`time[=<](\d+\.?\d*)\s*ms`)
	match := re.FindStringSubmatch(output)
	if len(match) > 1 {
		if val, err := strconv.ParseFloat(match[1], 64); err == nil {
			latency = &val
			reachable = true
		}
	}

	// Parse TTL / Hop Limit (supports "ttl=64", "TTL=128", "ttl: 64", "hlim=64")
	reTTL := regexp.MustCompile(`(?i)\b(?:ttl|hlim)[=:]\s*(\d+)`)
	matchTTL := reTTL.FindStringSubmatch(output)
	if len(matchTTL) > 1 {
		if val, err := strconv.Atoi(matchTTL[1]); err == nil {
			ttl = val
			reachable = true
		}
	}

	if stringsContainsIgnoreCase(output, "ttl=") || stringsContainsIgnoreCase(output, "hlim=") || stringsContainsIgnoreCase(output, "bytes from") {
		reachable = true
		if latency == nil {
			zero := float64(0)
			latency = &zero
		}
	}

	return reachable, latency, ttl
}

func pingHost(ctx context.Context, ip string) (bool, *float64) {
	reachable, latency, _ := pingHostWithDetails(ctx, ip)
	return reachable, latency
}

func (s *IcmpPingService) PingHostOutput(ctx context.Context, ip string, count int) string {
	if !isSafeHostOrIP(ip) {
		return "Error: Invalid or disallowed host/IP address format"
	}
	if count <= 0 {
		count = 4
	}
	if count > 10 {
		count = 10
	}

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "ping", "-n", strconv.Itoa(count), "-w", "2000", ip)
	} else {
		cmd = exec.CommandContext(ctx, "ping", "-c", strconv.Itoa(count), "-W", "2", ip)
	}

	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out

	_ = cmd.Run()
	res := out.String()
	if strings.TrimSpace(res) == "" {
		return fmt.Sprintf("PING %s (%s): 56 data bytes\nRequest timed out.\n\n--- %s ping statistics ---\n%d packets transmitted, 0 received, 100%% packet loss", ip, ip, ip, count)
	}
	return res
}

func stringsContainsIgnoreCase(s, substr string) bool {
	return len(s) >= len(substr) && regexp.MustCompile("(?i)"+regexp.QuoteMeta(substr)).MatchString(s)
}
