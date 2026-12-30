package metrics

import (
	"io"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestRegistryEmptyExposition(t *testing.T) {
	reg := NewRegistry()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/metrics", nil)
	reg.Handler().ServeHTTP(rec, req)

	if got := rec.Header().Get("Content-Type"); got != "text/plain; version=0.0.4; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	body, _ := io.ReadAll(rec.Body)
	text := string(body)
	if !strings.Contains(text, "# HELP kom_requests_total") || !strings.Contains(text, "# TYPE kom_requests_total counter") {
		t.Fatalf("missing request metric exposition: %q", text)
	}
	if !strings.Contains(text, "# HELP kom_request_duration_seconds") || !strings.Contains(text, "# TYPE kom_request_duration_seconds summary") {
		t.Fatalf("missing latency metric exposition: %q", text)
	}
}

func TestRegistryRecordsAndSorts(t *testing.T) {
	reg := NewRegistry()
	reg.IncRequest("/b", "OK")
	reg.IncRequest("/a", "OK")
	reg.IncRequest("/a", "OK")
	reg.IncRequest("/a", "Internal")
	reg.ObserveLatency("/b", 0.5)
	reg.ObserveLatency("/a", 0.25)
	reg.ObserveLatency("/a", 0.75)

	body := reg.render()
	if strings.Index(body, `method="/a",code="Internal"`) > strings.Index(body, `method="/b"`) {
		t.Fatalf("methods not sorted: %q", body)
	}
	if !strings.Contains(body, `kom_requests_total{code="Internal",method="/a"} 1`) {
		t.Fatalf("missing internal count: %q", body)
	}
	if !strings.Contains(body, `kom_requests_total{code="OK",method="/a"} 2`) {
		t.Fatalf("missing ok count: %q", body)
	}
	if !strings.Contains(body, `kom_request_duration_seconds_count{method="/a"} 2`) {
		t.Fatalf("missing latency count: %q", body)
	}
	if !strings.Contains(body, `kom_request_duration_seconds_sum{method="/a"} 1`) {
		t.Fatalf("missing latency sum: %q", body)
	}
	if body != reg.render() {
		t.Fatal("render output is not stable")
	}
}

func TestRegistryEscapesLabels(t *testing.T) {
	reg := NewRegistry()
	method := "a\"b\\c\nd"
	reg.IncRequest(method, "O\"K")
	body := reg.render()
	if !strings.Contains(body, `method="a\"b\\c\nd"`) {
		t.Fatalf("method label not escaped: %q", body)
	}
	if !strings.Contains(body, `code="O\"K"`) {
		t.Fatalf("code label not escaped: %q", body)
	}
	if got := escapeLabel("x\\y\"z\n"); got != `x\\y\"z\n` {
		t.Fatalf("escapeLabel = %q", got)
	}
}

func TestRegistryConcurrent(t *testing.T) {
	reg := NewRegistry()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				reg.IncRequest("/concurrent", "OK")
				reg.ObserveLatency("/concurrent", 0.001)
				_ = reg.render()
			}
		}()
	}
	wg.Wait()
	if !strings.Contains(reg.render(), `kom_requests_total{code="OK",method="/concurrent"} 1000`) {
		t.Fatalf("unexpected count: %q", reg.render())
	}
}

func TestRegistryNilSafety(t *testing.T) {
	var nilReg *Registry
	nilReg.IncRequest("/x", "OK")
	nilReg.ObserveLatency("/x", 1)
	if Default() == nil {
		t.Fatal("Default() is nil")
	}
	if body := nilReg.render(); !strings.Contains(body, "kom_requests_total") {
		t.Fatalf("nil render = %q", body)
	}
	nilReg.IncRequest("", "")
}
