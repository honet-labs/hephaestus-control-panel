package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"go-hephaestus/internal/database"
	"go-hephaestus/internal/logger"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	otellog "go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/log/global"
	"go.opentelemetry.io/otel/log/noop"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/jackc/pgx/v5"
)

// OTelExportSettings configures HCP's own OpenTelemetry trace and log export.
type OTelExportSettings struct {
	TracesEnabled bool              `json:"tracesEnabled"`
	LogsEnabled   bool              `json:"logsEnabled"`
	Endpoint      string            `json:"endpoint"`
	Protocol      string            `json:"protocol"`
	Insecure      bool              `json:"insecure"`
	Headers       map[string]string `json:"headers"`
	ServiceName   string            `json:"serviceName"`
	UpdatedAt     time.Time         `json:"updatedAt,omitempty"`
}

const (
	otelExportDefaultID          = "default"
	otelExportDefaultServiceName = "hephaestus-control-panel"
)

type OTelExportService struct {
	mu       sync.Mutex   // guards settings and providers
	logMu    sync.RWMutex // guards the active log emitter
	settings OTelExportSettings
	traceTP  *sdktrace.TracerProvider
	logLP    *sdklog.LoggerProvider
	otelLog  otellog.Logger
}

func NewOTelExportService() *OTelExportService {
	return &OTelExportService{settings: defaultOTelExportSettings()}
}

func defaultOTelExportSettings() OTelExportSettings {
	return OTelExportSettings{
		Protocol:    "grpc",
		Insecure:    true,
		Headers:     map[string]string{},
		ServiceName: otelExportDefaultServiceName,
	}
}

func normalizeOTelExportSettings(in OTelExportSettings) (OTelExportSettings, error) {
	in.Endpoint = strings.TrimSpace(in.Endpoint)
	in.Protocol = strings.ToLower(strings.TrimSpace(in.Protocol))
	if in.Protocol == "" {
		in.Protocol = "grpc"
	}
	if in.Protocol != "grpc" && in.Protocol != "http" {
		return in, fmt.Errorf("invalid protocol %q (use grpc or http)", in.Protocol)
	}
	in.ServiceName = strings.TrimSpace(in.ServiceName)
	if in.ServiceName == "" {
		in.ServiceName = otelExportDefaultServiceName
	}
	if in.Headers == nil {
		in.Headers = map[string]string{}
	}
	if (in.TracesEnabled || in.LogsEnabled) && in.Endpoint == "" {
		return in, errors.New("an OTLP endpoint is required to enable traces or logs")
	}
	if in.Endpoint != "" {
		if _, _, err := resolveOTLPEndpoint(in); err != nil {
			return in, err
		}
	}
	return in, nil
}

// resolveOTLPEndpoint returns the host:port the OTLP exporter should dial and
// whether the connection must be plaintext.
func resolveOTLPEndpoint(cfg OTelExportSettings) (string, bool, error) {
	raw := strings.TrimSpace(cfg.Endpoint)
	if raw == "" {
		return "", false, errors.New("endpoint is empty")
	}
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return "", false, fmt.Errorf("invalid endpoint %q", raw)
		}
		switch u.Scheme {
		case "http":
			return u.Host, true, nil
		case "https":
			return u.Host, false, nil
		default:
			return "", false, fmt.Errorf("unsupported endpoint scheme %q", u.Scheme)
		}
	}
	if _, _, err := net.SplitHostPort(raw); err != nil {
		return "", false, fmt.Errorf("endpoint must be host:port or a URL: %v", err)
	}
	return raw, cfg.Insecure, nil
}

// Init loads the saved settings and starts exporting if enabled.
func (s *OTelExportService) Init(ctx context.Context) {
	logger.SetSink(s.emitLog)

	settings, err := s.load(ctx)
	if err != nil {
		logger.Warn("OTelExport", "failed to load telemetry export settings", map[string]interface{}{"error": err.Error()})
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings = settings
	if err := s.reconfigureLocked(ctx, settings); err != nil {
		logger.Warn("OTelExport", "failed to start telemetry export", map[string]interface{}{"error": err.Error()})
	}
}

func (s *OTelExportService) GetSettings() OTelExportSettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

func (s *OTelExportService) SaveSettings(ctx context.Context, in OTelExportSettings) (OTelExportSettings, error) {
	norm, err := normalizeOTelExportSettings(in)
	if err != nil {
		return OTelExportSettings{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.persist(ctx, norm); err != nil {
		return OTelExportSettings{}, err
	}
	s.settings = norm
	if err := s.reconfigureLocked(ctx, norm); err != nil {
		return norm, err
	}
	return norm, nil
}

// TestSettings sends one span and/or log to the given endpoint without saving.
func (s *OTelExportService) TestSettings(ctx context.Context, in OTelExportSettings) error {
	norm, err := normalizeOTelExportSettings(in)
	if err != nil {
		return err
	}
	if norm.Endpoint == "" {
		return errors.New("an OTLP endpoint is required")
	}

	tctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	res, _ := resource.New(tctx, resource.WithAttributes(
		attribute.String("service.name", norm.ServiceName),
		attribute.String("service.namespace", "hephaestus-control-panel"),
	))

	sendTraces := norm.TracesEnabled
	sendLogs := norm.LogsEnabled
	if !sendTraces && !sendLogs {
		sendTraces, sendLogs = true, true
	}

	if sendTraces {
		exp, err := s.newTraceExporter(tctx, norm)
		if err != nil {
			return err
		}
		tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exp), sdktrace.WithResource(res))
		_, span := tp.Tracer("hcp-otel-test").Start(tctx, "hcp.otel.test")
		span.End()
		err = tp.ForceFlush(tctx)
		_ = tp.Shutdown(tctx)
		if err != nil {
			return fmt.Errorf("trace export failed: %w", err)
		}
	}

	if sendLogs {
		exp, err := s.newLogExporter(tctx, norm)
		if err != nil {
			return err
		}
		lp := sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewBatchProcessor(exp)), sdklog.WithResource(res))
		lg := lp.Logger("hcp-otel-test")
		var rec otellog.Record
		rec.SetTimestamp(time.Now())
		rec.SetObservedTimestamp(time.Now())
		rec.SetSeverity(otellog.SeverityInfo)
		rec.SetSeverityText("INFO")
		rec.SetBody(attribute.StringValue("hephaestus control panel telemetry export test"))
		lg.Emit(tctx, rec)
		err = lp.ForceFlush(tctx)
		_ = lp.Shutdown(tctx)
		if err != nil {
			return fmt.Errorf("log export failed: %w", err)
		}
	}

	return nil
}

func (s *OTelExportService) Shutdown(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shutdownLocked(ctx)
}

func (s *OTelExportService) reconfigureLocked(ctx context.Context, cfg OTelExportSettings) error {
	s.shutdownLocked(ctx)

	if cfg.Endpoint == "" || (!cfg.TracesEnabled && !cfg.LogsEnabled) {
		logger.Info("OTelExport", "telemetry export disabled")
		return nil
	}

	res, _ := resource.New(ctx, resource.WithAttributes(
		attribute.String("service.name", cfg.ServiceName),
		attribute.String("service.namespace", "hephaestus-control-panel"),
	))

	if cfg.TracesEnabled {
		exp, err := s.newTraceExporter(ctx, cfg)
		if err != nil {
			return fmt.Errorf("trace exporter: %w", err)
		}
		tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exp), sdktrace.WithResource(res))
		s.traceTP = tp
		otel.SetTracerProvider(tp)
	}

	if cfg.LogsEnabled {
		exp, err := s.newLogExporter(ctx, cfg)
		if err != nil {
			return fmt.Errorf("log exporter: %w", err)
		}
		lp := sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewBatchProcessor(exp)), sdklog.WithResource(res))
		s.logLP = lp
		global.SetLoggerProvider(lp)
		s.setLogEmitter(lp.Logger("hephaestus-control-panel"))
	} else {
		global.SetLoggerProvider(noop.NewLoggerProvider())
	}

	logger.Info("OTelExport", "telemetry export configured", map[string]interface{}{
		"endpoint": cfg.Endpoint,
		"protocol": cfg.Protocol,
		"traces":   cfg.TracesEnabled,
		"logs":     cfg.LogsEnabled,
	})
	return nil
}

func (s *OTelExportService) shutdownLocked(ctx context.Context) {
	if s.traceTP != nil {
		_ = s.traceTP.Shutdown(ctx)
		s.traceTP = nil
	}
	otel.SetTracerProvider(trace.NewNoopTracerProvider())
	if s.logLP != nil {
		_ = s.logLP.Shutdown(ctx)
		s.logLP = nil
	}
	global.SetLoggerProvider(noop.NewLoggerProvider())
	s.setLogEmitter(nil)
}

func (s *OTelExportService) setLogEmitter(lg otellog.Logger) {
	s.logMu.Lock()
	s.otelLog = lg
	s.logMu.Unlock()
}

func (s *OTelExportService) emitLog(entry logger.LogEntry) {
	s.logMu.RLock()
	lg := s.otelLog
	s.logMu.RUnlock()
	if lg == nil {
		return
	}

	var rec otellog.Record
	rec.SetTimestamp(entry.Timestamp)
	rec.SetObservedTimestamp(time.Now())
	rec.SetSeverity(otelSeverity(entry.Level))
	rec.SetSeverityText(entry.Level)
	rec.SetBody(attribute.StringValue(entry.Message))

	attrs := []attribute.KeyValue{attribute.String("module", entry.Module)}
	if entry.Error != "" {
		attrs = append(attrs, attribute.String("error", entry.Error))
	}
	if len(entry.Fields) > 0 {
		if b, err := json.Marshal(entry.Fields); err == nil {
			attrs = append(attrs, attribute.String("fields", string(b)))
		}
	}
	rec.AddAttributes(attrs...)
	lg.Emit(context.Background(), rec)
}

func otelSeverity(level string) otellog.Severity {
	switch strings.ToUpper(level) {
	case "ERROR", "FATAL":
		return otellog.SeverityError
	case "WARN", "WARNING":
		return otellog.SeverityWarn
	case "DEBUG":
		return otellog.SeverityDebug
	case "TRACE":
		return otellog.SeverityTrace
	default:
		return otellog.SeverityInfo
	}
}

func (s *OTelExportService) newTraceExporter(ctx context.Context, cfg OTelExportSettings) (sdktrace.SpanExporter, error) {
	hostport, insecure, err := resolveOTLPEndpoint(cfg)
	if err != nil {
		return nil, err
	}
	if cfg.Protocol == "http" {
		opts := []otlptracehttp.Option{otlptracehttp.WithEndpoint(hostport)}
		if insecure {
			opts = append(opts, otlptracehttp.WithInsecure())
		}
		if len(cfg.Headers) > 0 {
			opts = append(opts, otlptracehttp.WithHeaders(cfg.Headers))
		}
		return otlptracehttp.New(ctx, opts...)
	}
	opts := []otlptracegrpc.Option{otlptracegrpc.WithEndpoint(hostport)}
	if insecure {
		opts = append(opts, otlptracegrpc.WithInsecure())
	}
	if len(cfg.Headers) > 0 {
		opts = append(opts, otlptracegrpc.WithHeaders(cfg.Headers))
	}
	return otlptracegrpc.New(ctx, opts...)
}

func (s *OTelExportService) newLogExporter(ctx context.Context, cfg OTelExportSettings) (sdklog.Exporter, error) {
	hostport, insecure, err := resolveOTLPEndpoint(cfg)
	if err != nil {
		return nil, err
	}
	if cfg.Protocol == "http" {
		opts := []otlploghttp.Option{otlploghttp.WithEndpoint(hostport)}
		if insecure {
			opts = append(opts, otlploghttp.WithInsecure())
		}
		if len(cfg.Headers) > 0 {
			opts = append(opts, otlploghttp.WithHeaders(cfg.Headers))
		}
		return otlploghttp.New(ctx, opts...)
	}
	opts := []otlploggrpc.Option{otlploggrpc.WithEndpoint(hostport)}
	if insecure {
		opts = append(opts, otlploggrpc.WithInsecure())
	}
	if len(cfg.Headers) > 0 {
		opts = append(opts, otlploggrpc.WithHeaders(cfg.Headers))
	}
	return otlploggrpc.New(ctx, opts...)
}

func (s *OTelExportService) load(ctx context.Context) (OTelExportSettings, error) {
	st := defaultOTelExportSettings()
	pool, err := database.GetPool()
	if err != nil {
		return st, err
	}
	var headers []byte
	err = pool.QueryRow(ctx, `SELECT traces_enabled, logs_enabled, endpoint, protocol, insecure, headers, service_name, updated_at FROM otel_export_settings WHERE id = $1`, otelExportDefaultID).
		Scan(&st.TracesEnabled, &st.LogsEnabled, &st.Endpoint, &st.Protocol, &st.Insecure, &headers, &st.ServiceName, &st.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if len(headers) > 0 {
		_ = json.Unmarshal(headers, &st.Headers)
	}
	if st.Headers == nil {
		st.Headers = map[string]string{}
	}
	return st, nil
}

func (s *OTelExportService) persist(ctx context.Context, st OTelExportSettings) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	headers, err := json.Marshal(st.Headers)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO otel_export_settings (id, traces_enabled, logs_enabled, endpoint, protocol, insecure, headers, service_name, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		ON CONFLICT (id) DO UPDATE SET
			traces_enabled = EXCLUDED.traces_enabled,
			logs_enabled = EXCLUDED.logs_enabled,
			endpoint = EXCLUDED.endpoint,
			protocol = EXCLUDED.protocol,
			insecure = EXCLUDED.insecure,
			headers = EXCLUDED.headers,
			service_name = EXCLUDED.service_name,
			updated_at = NOW()`,
		otelExportDefaultID, st.TracesEnabled, st.LogsEnabled, st.Endpoint, st.Protocol, st.Insecure, headers, st.ServiceName)
	return err
}
