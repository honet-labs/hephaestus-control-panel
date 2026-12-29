package services

import "testing"

func TestResolveOTLPEndpoint(t *testing.T) {
	cases := []struct {
		in           string
		wantHost     string
		wantInsecure bool
		wantErr      bool
	}{
		{"10.20.3.36:4317", "10.20.3.36:4317", true, false},
		{"http://apm.local:4318", "apm.local:4318", true, false},
		{"https://apm.local:4318", "apm.local:4318", false, false},
		{"apm.local", "", false, true},
	}
	for _, c := range cases {
		host, insecure, err := resolveOTLPEndpoint(OTelExportSettings{Endpoint: c.in, Insecure: true})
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
	if _, err := normalizeOTelExportSettings(OTelExportSettings{TracesEnabled: true}); err == nil {
		t.Error("expected error when enabled without endpoint")
	}
	if _, err := normalizeOTelExportSettings(OTelExportSettings{Protocol: "carrier-pigeon", Endpoint: "x:1"}); err == nil {
		t.Error("expected error for invalid protocol")
	}
	out, err := normalizeOTelExportSettings(OTelExportSettings{Endpoint: "host:4317"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Protocol != "grpc" || out.ServiceName != otelExportDefaultServiceName || out.Headers == nil {
		t.Errorf("unexpected defaults: %+v", out)
	}
}
