package services

import "testing"

func TestResolveOTLPEndpoint(t *testing.T) {
	cases := []struct {
		in           string
		insecure     bool
		wantHost     string
		wantInsecure bool
		wantErr      bool
	}{
		{"10.20.3.36:4317", true, "10.20.3.36:4317", true, false},
		{"http://apm.local:4318", false, "apm.local:4318", true, false},
		{"https://apm.local:4318", true, "apm.local:4318", false, false},
		{"apm.local", true, "", false, true},
	}
	for _, c := range cases {
		host, insecure, err := resolveOTLPEndpoint(c.in, c.insecure)
		if c.wantErr {
			if err == nil {
				t.Errorf("%s: expected error", c.in)
			}
			continue
		}
		if err != nil || host != c.wantHost || insecure != c.wantInsecure {
			t.Errorf("%s: got host=%q insecure=%v err=%v", c.in, host, insecure, err)
		}
	}
}

func TestNormalizeOTelExportSettings(t *testing.T) {
	// Each signal is validated independently: enabling traces without an endpoint
	// must fail even when logs are configured.
	_, err := normalizeOTelExportSettings(OTelExportSettings{
		Traces: OTelSignalSettings{Enabled: true},
		Logs:   OTelSignalSettings{Endpoint: "host:4317"},
	})
	if err == nil {
		t.Error("expected error when traces enabled without endpoint")
	}

	_, err = normalizeOTelExportSettings(OTelExportSettings{
		Traces: OTelSignalSettings{Endpoint: "host:4317", Protocol: "carrier-pigeon"},
	})
	if err == nil {
		t.Error("expected error for invalid protocol")
	}

	out, err := normalizeOTelExportSettings(OTelExportSettings{
		Traces: OTelSignalSettings{Endpoint: "traces:4317"},
		Logs:   OTelSignalSettings{Endpoint: "logs:4318", Protocol: "HTTP"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.ServiceName != otelExportDefaultServiceName {
		t.Errorf("unexpected service name: %q", out.ServiceName)
	}
	if out.Traces.Protocol != "grpc" || out.Logs.Protocol != "http" {
		t.Errorf("protocol defaults not applied: %+v", out)
	}
	if out.Traces.Headers == nil || out.Logs.Headers == nil {
		t.Errorf("headers must be initialized: %+v", out)
	}
}
