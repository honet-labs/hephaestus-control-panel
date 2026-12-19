package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/repository"
)

// ZabbixService talks to the Zabbix JSON-RPC API using an API token (Zabbix 5.4+).
// Read-only: version, hosts, items and history.
type ZabbixService struct {
	zabbixRepo *repository.ZabbixRepository
	client     *http.Client
}

func NewZabbixService(zabbixRepo *repository.ZabbixRepository) *ZabbixService {
	return &ZabbixService{
		zabbixRepo: zabbixRepo,
		client: &http.Client{
			Timeout:       15 * time.Second,
			CheckRedirect: config.RejectIntegrationRedirect,
			Transport:     &http.Transport{TLSClientConfig: config.IntegrationTLSConfig()},
		},
	}
}

type zabbixRPCResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
		Data    string `json:"data"`
	} `json:"error"`
}

func (s *ZabbixService) rpc(ctx context.Context, host, token, method string, params interface{}, out interface{}) error {
	endpoint := strings.TrimRight(host, "/")
	endpoint = strings.TrimSuffix(endpoint, "/api_jsonrpc.php") + "/api_jsonrpc.php"
	body, err := json.Marshal(map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
		"id":      1,
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json-rpc")
	// Zabbix 6.4+ rejects apiinfo.version when the token header is present.
	if token != "" && method != "apiinfo.version" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to reach Zabbix at %s: %w", endpoint, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("Zabbix rejected the API token (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Zabbix returned HTTP %d", resp.StatusCode)
	}

	var rpcResp zabbixRPCResponse
	if err := json.NewDecoder(resp.Body).Decode(&rpcResp); err != nil {
		return fmt.Errorf("invalid Zabbix response (not JSON-RPC?): %w", err)
	}
	if rpcResp.Error != nil {
		msg := rpcResp.Error.Message
		if rpcResp.Error.Data != "" {
			msg += ": " + rpcResp.Error.Data
		}
		return fmt.Errorf("Zabbix API error: %s", msg)
	}
	if out == nil || len(rpcResp.Result) == 0 {
		return nil
	}
	return json.Unmarshal(rpcResp.Result, out)
}

// GetVersion returns the Zabbix server version (also proves the endpoint is a Zabbix API)
func (s *ZabbixService) GetVersion(ctx context.Context, host, token string) (string, error) {
	var version string
	if err := s.rpc(ctx, host, token, "apiinfo.version", []interface{}{}, &version); err != nil {
		return "", err
	}
	return version, nil
}

// TestConnection verifies endpoint + token and returns the server version
func (s *ZabbixService) TestConnection(ctx context.Context, host, token string) (string, error) {
	version, err := s.GetVersion(ctx, host, token)
	if err != nil {
		return "", err
	}
	// host.get also proves the token has read permission
	var hosts []domain.ZabbixHost
	if err := s.rpc(ctx, host, token, "host.get", map[string]interface{}{
		"output":    []string{"hostid"},
		"limit":     1,
		"monitored": true,
	}, &hosts); err != nil {
		return "", err
	}
	return version, nil
}

func (s *ZabbixService) GetHosts(ctx context.Context, cfg *domain.ZabbixConfig) ([]domain.ZabbixHost, error) {
	var raw []struct {
		HostID     string `json:"hostid"`
		Host       string `json:"host"`
		Name       string `json:"name"`
		Interfaces []struct {
			IP   string `json:"ip"`
			Main string `json:"main"`
		} `json:"interfaces"`
	}
	err := s.rpc(ctx, cfg.Host, cfg.APIToken, "host.get", map[string]interface{}{
		"output":           []string{"hostid", "host", "name"},
		"selectInterfaces": []string{"ip", "main"},
		"monitored":        true,
		"sortfield":        "name",
	}, &raw)
	if err != nil {
		return nil, err
	}

	hosts := make([]domain.ZabbixHost, 0, len(raw))
	for _, h := range raw {
		ip := ""
		for _, iface := range h.Interfaces {
			if iface.Main == "1" {
				ip = iface.IP
				break
			}
		}
		if ip == "" && len(h.Interfaces) > 0 {
			ip = h.Interfaces[0].IP
		}
		hosts = append(hosts, domain.ZabbixHost{ID: h.HostID, Name: h.Name, Host: h.Host, IP: ip})
	}
	return hosts, nil
}

// GetItems lists numeric items of a host that support history
func (s *ZabbixService) GetItems(ctx context.Context, cfg *domain.ZabbixConfig, hostID string) ([]domain.ZabbixItem, error) {
	var raw []struct {
		ItemID    string `json:"itemid"`
		Name      string `json:"name"`
		Key       string `json:"key_"`
		Units     string `json:"units"`
		ValueType string `json:"value_type"`
	}
	err := s.rpc(ctx, cfg.Host, cfg.APIToken, "item.get", map[string]interface{}{
		"output":    []string{"itemid", "name", "key_", "units", "value_type"},
		"hostids":   []string{hostID},
		"monitored": true,
		"filter": map[string]interface{}{
			"status":     0,
			"value_type": []int{0, 3}, // float and unsigned
		},
		"sortfield": "name",
	}, &raw)
	if err != nil {
		return nil, err
	}

	items := make([]domain.ZabbixItem, 0, len(raw))
	for _, it := range raw {
		vt, _ := strconv.Atoi(it.ValueType)
		items = append(items, domain.ZabbixItem{ID: it.ItemID, Name: it.Name, Key: it.Key, Units: it.Units, ValueType: vt})
	}
	return items, nil
}

// GetItemValues returns monitored numeric items with their latest value for the given hosts
func (s *ZabbixService) GetItemValues(ctx context.Context, cfg *domain.ZabbixConfig, hostIDs []string) ([]ZabbixItemValue, error) {
	if len(hostIDs) == 0 {
		return nil, nil
	}
	var raw []struct {
		HostID    string `json:"hostid"`
		ItemID    string `json:"itemid"`
		Name      string `json:"name"`
		Key       string `json:"key_"`
		Units     string `json:"units"`
		ValueType string `json:"value_type"`
		LastValue string `json:"lastvalue"`
	}
	err := s.rpc(ctx, cfg.Host, cfg.APIToken, "item.get", map[string]interface{}{
		"output":    []string{"hostid", "itemid", "name", "key_", "units", "value_type", "lastvalue"},
		"hostids":   hostIDs,
		"monitored": true,
		"filter": map[string]interface{}{
			"status":     0,
			"value_type": []int{0, 3},
		},
	}, &raw)
	if err != nil {
		return nil, err
	}
	items := make([]ZabbixItemValue, 0, len(raw))
	for _, it := range raw {
		vt, _ := strconv.Atoi(it.ValueType)
		items = append(items, ZabbixItemValue{
			HostID: it.HostID, ItemID: it.ItemID, Name: it.Name, Key: it.Key, Units: it.Units,
			ValueType: vt, LastValue: it.LastValue,
		})
	}
	return items, nil
}

func zabbixWindow(timeRange string) (time.Time, time.Time, string) {
	now := time.Now()
	var start time.Time
	switch timeRange {
	case "1h":
		start = now.Add(-time.Hour)
	case "6h":
		start = now.Add(-6 * time.Hour)
	case "7d":
		start = now.Add(-7 * 24 * time.Hour)
	case "30d":
		start = now.Add(-30 * 24 * time.Hour)
	default:
		start = now.Add(-24 * time.Hour)
	}
	labelFmt := "15:04"
	if timeRange == "7d" || timeRange == "30d" {
		labelFmt = "01/02 15:04"
	}
	return start, now, labelFmt
}

// GetHistory returns a downsampled numeric series for one item
func (s *ZabbixService) GetHistory(ctx context.Context, cfg *domain.ZabbixConfig, hostID, itemID, timeRange string) ([]domain.ReportDataPoint, string, error) {
	var items []struct {
		ItemID    string `json:"itemid"`
		Name      string `json:"name"`
		Units     string `json:"units"`
		ValueType string `json:"value_type"`
	}
	if err := s.rpc(ctx, cfg.Host, cfg.APIToken, "item.get", map[string]interface{}{
		"output":  []string{"itemid", "name", "units", "value_type"},
		"itemids": []string{itemID},
		"hostids": []string{hostID},
	}, &items); err != nil {
		return nil, "", err
	}
	if len(items) == 0 {
		return nil, "", fmt.Errorf("Zabbix item not found on the selected host")
	}
	valueType, _ := strconv.Atoi(items[0].ValueType)

	start, end, labelFmt := zabbixWindow(timeRange)

	var history []struct {
		Clock string `json:"clock"`
		Value string `json:"value"`
	}
	err := s.rpc(ctx, cfg.Host, cfg.APIToken, "history.get", map[string]interface{}{
		"output":    "extend",
		"history":   valueType,
		"itemids":   []string{itemID},
		"time_from": start.Unix(),
		"time_till": end.Unix(),
		"sortfield": "clock",
		"sortorder": "ASC",
		"limit":     5000,
	}, &history)
	if err != nil {
		return nil, items[0].Units, err
	}

	points := make([]domain.ReportDataPoint, 0, len(history))
	for _, h := range history {
		v, err := strconv.ParseFloat(h.Value, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		clock, _ := strconv.ParseInt(h.Clock, 10, 64)
		t := time.Unix(clock, 0).UTC()
		points = append(points, domain.ReportDataPoint{
			Timestamp: t.Format(time.RFC3339),
			Label:     t.Format(labelFmt),
			Value:     math.Round(v*100) / 100,
		})
	}

	return downsamplePoints(points, 240), items[0].Units, nil
}

// downsamplePoints buckets points by averaging so charts stay readable
func downsamplePoints(points []domain.ReportDataPoint, max int) []domain.ReportDataPoint {
	if len(points) <= max {
		return points
	}
	bucketSize := (len(points) + max - 1) / max
	out := make([]domain.ReportDataPoint, 0, max)
	for i := 0; i < len(points); i += bucketSize {
		end := i + bucketSize
		if end > len(points) {
			end = len(points)
		}
		sum := 0.0
		for _, p := range points[i:end] {
			sum += p.Value
		}
		mid := points[(i+end)/2]
		out = append(out, domain.ReportDataPoint{
			Timestamp: mid.Timestamp,
			Label:     mid.Label,
			Value:     math.Round(sum/float64(end-i)*100) / 100,
		})
	}
	return out
}
