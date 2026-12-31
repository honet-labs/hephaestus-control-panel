package services

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"encoding/json"
	"go-hephaestus/internal/core/domain"
)

type promVectorResponse struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Value  []interface{}     `json:"value"` // [unix_timestamp, "value_string"]
		} `json:"result"`
	} `json:"data"`
}

type promMatrixResponse struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Values [][]interface{}   `json:"values"` // [[unix_timestamp, "value_string"], ...]
		} `json:"result"`
	} `json:"data"`
}

func (s *MonitoringInstanceService) executeInstantQuery(ctx context.Context, promQL string) (*promVectorResponse, error) {
	raw, err := s.promService.QueryPromQLRaw(ctx, promQL)
	if err != nil {
		return nil, err
	}

	var res promVectorResponse
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

func (s *MonitoringInstanceService) executeRangeQuery(ctx context.Context, promQL string, start, end time.Time, step string) (*promMatrixResponse, error) {
	raw, err := s.promService.QueryRangePromQL(ctx, promQL, start, end, step)
	if err != nil {
		return nil, err
	}

	var res promMatrixResponse
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

func parseFloat(val interface{}) (float64, bool) {
	switch v := val.(type) {
	case float64:
		return v, true
	case string:
		f, err := strconv.ParseFloat(v, 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func formatBytes(bytes float64) string {
	const unit = 1024.0
	if bytes < unit {
		return fmt.Sprintf("%.0f B", bytes)
	}
	div, exp := unit, 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	units := []string{"KB", "MB", "GB", "TB", "PB"}
	if exp < len(units) {
		return fmt.Sprintf("%.1f %s", bytes/div, units[exp])
	}
	return fmt.Sprintf("%.1f GB", bytes/(1024*1024*1024))
}

func getInstancePattern(inst *domain.MonitoringInstance) string {
	if strings.TrimSpace(inst.PrometheusTarget) != "" {
		t := strings.TrimSpace(inst.PrometheusTarget)
		if h, _, err := net.SplitHostPort(t); err == nil {
			return fmt.Sprintf(`^(%s|%s(:[0-9]+)?)$`, regexp.QuoteMeta(t), regexp.QuoteMeta(h))
		}
		return fmt.Sprintf(`^(%s|%s(:[0-9]+)?)$`, regexp.QuoteMeta(t), regexp.QuoteMeta(t))
	}
	targetHost := strings.TrimSpace(inst.IPAddress)
	if targetHost == "" {
		targetHost = strings.TrimSpace(inst.Host)
	}
	if targetHost == "" {
		return ".*"
	}
	return fmt.Sprintf(`^%s(:[0-9]+)?$`, regexp.QuoteMeta(targetHost))
}
