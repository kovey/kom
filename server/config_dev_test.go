package server

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var devEnvKeys = []string{
	"APP_TIME_ZONE", "APP_ETCD_OPEN", "APP_PPROF_OPEN", "APP_TEST_OPEN",
	"SERV_HOST", "SERV_PORT", "SERV_TTL", "SERV_NAME", "SERV_GROUP",
	"SERV_WEIGHT", "SERV_VERSION", "ETCD_TIMEOUT", "ETCD_USERNAME",
	"ETCD_PASSWORD", "ETCD_NAMESPACE", "ETCD_ENDPOINTS", "DEBUG_FORMAT",
	"SERV_TLS_OPEN", "SERV_REFLECTION_OPEN", "APP_ADMIN_TOKEN", "APP_PPROF_HOST",
	"APP_PPROF_PORT", "APP_TEST_HOST", "APP_TEST_PORT", "APP_TEST_BODY_LIMIT",
	"SERV_METRICS_OPEN", "SERV_METRICS_HOST", "SERV_METRICS_PORT", "SERV_METRICS_TOKEN",
	"SERV_TLS_CERT", "SERV_TLS_KEY", "SERV_TLS_CA", "SERV_TLS_CLIENT_AUTH",
	"SERV_MAX_RECV_SIZE", "SERV_MAX_SEND_SIZE", "SERV_REQUEST_TIMEOUT",
	"SERV_SHUTDOWN_TIMEOUT", "SERV_RATE_LIMIT_QPS", "SERV_MAX_INFLIGHT",
	"SERV_LOG_PAYLOAD", "SERV_LOG_MAX_BODY", "SERV_AUTH_TOKEN",
}

func devClearEnv(t *testing.T) {
	t.Helper()
	for _, key := range devEnvKeys {
		t.Setenv(key, "")
	}
}

func TestDevConfigDefaults(t *testing.T) {
	devClearEnv(t)
	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig defaults error: %v", err)
	}
	if cfg.Host != "0.0.0.0" || cfg.Port != 8081 {
		t.Fatalf("host/port = %s/%d", cfg.Host, cfg.Port)
	}
	if cfg.Name != "kom" || cfg.Group != "default" || cfg.Version != "dev" || cfg.Weight != 1 || cfg.TTL != 10 {
		t.Fatalf("service identity = %+v", cfg)
	}
	if cfg.TimeZone != time.UTC {
		t.Fatalf("TimeZone = %v, want UTC", cfg.TimeZone)
	}
	if cfg.EtcdOpen || cfg.PprofOpen || cfg.TestOpen || cfg.MetricsOpen || cfg.Reflection || cfg.LogPayload {
		t.Fatalf("defaults should disable optional features: %+v", cfg)
	}
	if cfg.PprofHost != "127.0.0.1" || cfg.TestHost != "127.0.0.1" || cfg.MetricsHost != "127.0.0.1" {
		t.Fatalf("default hosts not loopback: %+v", cfg)
	}
	if cfg.PprofPort != 8081+10001 || cfg.TestPort != 8081+10000 || cfg.MetricsPort != 8081+10002 {
		t.Fatalf("derived ports = %d/%d/%d", cfg.PprofPort, cfg.TestPort, cfg.MetricsPort)
	}
	if cfg.AdminToken != "" || cfg.MetricsToken != "" {
		t.Fatalf("tokens should be empty: %q/%q", cfg.AdminToken, cfg.MetricsToken)
	}
	if cfg.MaxRecvMsgSize != 4<<20 || cfg.MaxSendMsgSize != 4<<20 {
		t.Fatalf("msg sizes = %d/%d", cfg.MaxRecvMsgSize, cfg.MaxSendMsgSize)
	}
	if cfg.RequestTimeout != 10*time.Second || cfg.ShutdownTimeout != 15*time.Second {
		t.Fatalf("timeouts = %v/%v", cfg.RequestTimeout, cfg.ShutdownTimeout)
	}
	if cfg.LogMaxBody != 1024 || cfg.TestBodyLimit != 1<<20 {
		t.Fatalf("limits = %d/%d", cfg.LogMaxBody, cfg.TestBodyLimit)
	}
	if cfg.TLS != nil || cfg.EtcdNamespace != "default" || cfg.DebugFormat != "" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestDevConfigOverrides(t *testing.T) {
	devClearEnv(t)
	set := map[string]string{
		"SERV_HOST": "127.0.0.1", "SERV_PORT": "9090", "SERV_NAME": "svc",
		"SERV_GROUP": "grp", "SERV_VERSION": "v1", "SERV_WEIGHT": "5", "SERV_TTL": "20",
		"APP_TIME_ZONE": "Asia/Shanghai", "DEBUG_FORMAT": "json",
		"APP_ETCD_OPEN": "true", "ETCD_ENDPOINTS": "127.0.0.1:2379, 127.0.0.2:2379,,",
		"ETCD_TIMEOUT": "5", "ETCD_USERNAME": "u", "ETCD_PASSWORD": "p", "ETCD_NAMESPACE": "ns",
		"APP_PPROF_OPEN": "true", "APP_PPROF_HOST": "127.0.0.1", "APP_PPROF_PORT": "19000",
		"APP_TEST_OPEN": "true", "APP_TEST_HOST": "localhost", "APP_TEST_PORT": "19001",
		"APP_TEST_BODY_LIMIT": "2048", "APP_ADMIN_TOKEN": "tok",
		"SERV_METRICS_OPEN": "true", "SERV_METRICS_HOST": "127.0.0.1", "SERV_METRICS_PORT": "19002",
		"SERV_MAX_RECV_SIZE": "1024", "SERV_MAX_SEND_SIZE": "2048",
		"SERV_REQUEST_TIMEOUT": "3", "SERV_SHUTDOWN_TIMEOUT": "4",
		"SERV_RATE_LIMIT_QPS": "12.5", "SERV_MAX_INFLIGHT": "7",
		"SERV_REFLECTION_OPEN": "true", "SERV_LOG_PAYLOAD": "true", "SERV_LOG_MAX_BODY": "256",
	}
	for k, v := range set {
		t.Setenv(k, v)
	}
	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig error: %v", err)
	}
	if cfg.Host != "127.0.0.1" || cfg.Port != 9090 || cfg.Name != "svc" || cfg.Group != "grp" ||
		cfg.Version != "v1" || cfg.Weight != 5 || cfg.TTL != 20 {
		t.Fatalf("identity = %+v", cfg)
	}
	if cfg.TimeZone == nil || cfg.TimeZone.String() != "Asia/Shanghai" {
		t.Fatalf("TimeZone = %v", cfg.TimeZone)
	}
	if cfg.DebugFormat != "json" || !cfg.EtcdOpen || cfg.EtcdTimeout != 5 ||
		cfg.EtcdUsername != "u" || cfg.EtcdPassword != "p" || cfg.EtcdNamespace != "ns" {
		t.Fatalf("etcd config = %+v", cfg)
	}
	if len(cfg.Endpoints) != 2 || cfg.Endpoints[0] != "127.0.0.1:2379" || cfg.Endpoints[1] != "127.0.0.2:2379" {
		t.Fatalf("endpoints = %#v", cfg.Endpoints)
	}
	if !cfg.PprofOpen || cfg.PprofPort != 19000 || !cfg.TestOpen || cfg.TestPort != 19001 ||
		cfg.TestBodyLimit != 2048 || cfg.AdminToken != "tok" || !cfg.MetricsOpen || cfg.MetricsPort != 19002 {
		t.Fatalf("http config = %+v", cfg)
	}
	if cfg.MetricsToken != "tok" {
		t.Fatalf("MetricsToken fallback = %q, want tok", cfg.MetricsToken)
	}
	if cfg.MaxRecvMsgSize != 1024 || cfg.MaxSendMsgSize != 2048 || cfg.RequestTimeout != 3*time.Second ||
		cfg.ShutdownTimeout != 4*time.Second || cfg.RateLimitQPS != 12.5 || cfg.MaxInflight != 7 ||
		!cfg.Reflection || !cfg.LogPayload || cfg.LogMaxBody != 256 {
		t.Fatalf("runtime config = %+v", cfg)
	}
}

func TestDevConfigPortBoundaries(t *testing.T) {
	cases := []struct {
		port    string
		wantErr bool
		want    int
	}{
		{"0", true, 0},
		{"-1", true, 0},
		{"65536", true, 0},
		{"65535", false, 65535},
		{"65534", false, 65534},
		{"abc", false, 8081},
	}
	for _, tc := range cases {
		devClearEnv(t)
		t.Setenv("SERV_PORT", tc.port)
		cfg, err := loadConfig()
		if tc.wantErr {
			if err == nil {
				t.Fatalf("port %s expected error", tc.port)
			}
			continue
		}
		if err != nil {
			t.Fatalf("port %s error: %v", tc.port, err)
		}
		if cfg.Port != tc.want {
			t.Fatalf("port %s = %d, want %d", tc.port, cfg.Port, tc.want)
		}
	}
}

func TestDevConfigFallbacks(t *testing.T) {
	devClearEnv(t)
	t.Setenv("SERV_TTL", "0")
	t.Setenv("SERV_MAX_RECV_SIZE", "abc")
	t.Setenv("SERV_MAX_SEND_SIZE", "-5")
	t.Setenv("SERV_REQUEST_TIMEOUT", "0")
	t.Setenv("SERV_SHUTDOWN_TIMEOUT", "-2")
	t.Setenv("SERV_LOG_MAX_BODY", "0")
	t.Setenv("APP_TEST_BODY_LIMIT", "bad")
	t.Setenv("SERV_RATE_LIMIT_QPS", "bad")
	t.Setenv("SERV_MAX_INFLIGHT", "-3")
	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig error: %v", err)
	}
	if cfg.TTL != 10 || cfg.MaxRecvMsgSize != 4<<20 || cfg.MaxSendMsgSize != 4<<20 {
		t.Fatalf("fallbacks = %+v", cfg)
	}
	if cfg.RequestTimeout != 10*time.Second || cfg.ShutdownTimeout != 15*time.Second {
		t.Fatalf("timeouts = %v/%v", cfg.RequestTimeout, cfg.ShutdownTimeout)
	}
	if cfg.LogMaxBody != 1024 || cfg.TestBodyLimit != 1<<20 || cfg.RateLimitQPS != 0 || cfg.MaxInflight != 0 {
		t.Fatalf("limits = %+v", cfg)
	}
}

func TestDevConfigInvalidValues(t *testing.T) {
	cases := []struct {
		key string
		val string
	}{
		{"APP_TIME_ZONE", "Bad/Zone"},
		{"SERV_WEIGHT", "-1"},
		{"APP_ETCD_OPEN", "true"},
		{"APP_ETCD_OPEN", "false"},
	}
	for _, tc := range cases[:2] {
		devClearEnv(t)
		t.Setenv(tc.key, tc.val)
		if _, err := loadConfig(); err == nil {
			t.Fatalf("%s=%s expected error", tc.key, tc.val)
		}
	}

	devClearEnv(t)
	t.Setenv("APP_ETCD_OPEN", "true")
	if _, err := loadConfig(); err == nil {
		t.Fatal("etcd open without endpoints expected error")
	}
	devClearEnv(t)
	t.Setenv("APP_ETCD_OPEN", "true")
	t.Setenv("ETCD_ENDPOINTS", " , , ")
	if _, err := loadConfig(); err == nil {
		t.Fatal("etcd open with empty endpoints expected error")
	}
	devClearEnv(t)
	t.Setenv("APP_ETCD_OPEN", "true")
	t.Setenv("ETCD_ENDPOINTS", "127.0.0.1:2379")
	t.Setenv("ETCD_TIMEOUT", "0")
	if _, err := loadConfig(); err == nil {
		t.Fatal("etcd open with zero timeout expected error")
	}
}

func TestDevConfigSecurityValidation(t *testing.T) {
	devClearEnv(t)
	t.Setenv("APP_TEST_OPEN", "true")
	t.Setenv("APP_TEST_HOST", "0.0.0.0")
	if _, err := loadConfig(); err == nil {
		t.Fatal("non-loopback test console without token expected error")
	}
	t.Setenv("APP_ADMIN_TOKEN", "tok")
	if _, err := loadConfig(); err != nil {
		t.Fatalf("non-loopback test console with token error: %v", err)
	}

	devClearEnv(t)
	t.Setenv("APP_PPROF_OPEN", "true")
	t.Setenv("APP_PPROF_HOST", "0.0.0.0")
	if _, err := loadConfig(); err == nil {
		t.Fatal("non-loopback pprof without token expected error")
	}
	t.Setenv("APP_ADMIN_TOKEN", "tok")
	if _, err := loadConfig(); err != nil {
		t.Fatalf("non-loopback pprof with token error: %v", err)
	}
	devClearEnv(t)
	t.Setenv("APP_PPROF_OPEN", "true")
	t.Setenv("APP_PPROF_HOST", "localhost")
	if _, err := loadConfig(); err != nil {
		t.Fatalf("loopback pprof error: %v", err)
	}

	devClearEnv(t)
	t.Setenv("SERV_METRICS_OPEN", "true")
	t.Setenv("SERV_METRICS_HOST", "0.0.0.0")
	if _, err := loadConfig(); err == nil {
		t.Fatal("non-loopback metrics without token expected error")
	}
	t.Setenv("SERV_METRICS_TOKEN", "mtok")
	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("metrics with token error: %v", err)
	}
	if cfg.MetricsToken != "mtok" {
		t.Fatalf("MetricsToken = %q", cfg.MetricsToken)
	}
	devClearEnv(t)
	t.Setenv("SERV_METRICS_OPEN", "true")
	t.Setenv("SERV_METRICS_HOST", "0.0.0.0")
	t.Setenv("APP_ADMIN_TOKEN", "atok")
	cfg, err = loadConfig()
	if err != nil {
		t.Fatalf("metrics fallback token error: %v", err)
	}
	if cfg.MetricsToken != "atok" {
		t.Fatalf("MetricsToken fallback = %q", cfg.MetricsToken)
	}
}

func TestDevConfigDerivedPortValidation(t *testing.T) {
	devClearEnv(t)
	t.Setenv("APP_PPROF_OPEN", "true")
	t.Setenv("APP_PPROF_PORT", "70000")
	if _, err := loadConfig(); err == nil {
		t.Fatal("invalid pprof port expected error")
	}
	devClearEnv(t)
	t.Setenv("APP_TEST_OPEN", "true")
	t.Setenv("APP_TEST_PORT", "0")
	if _, err := loadConfig(); err == nil {
		t.Fatal("invalid admin port expected error")
	}
	devClearEnv(t)
	t.Setenv("SERV_METRICS_OPEN", "true")
	t.Setenv("SERV_METRICS_PORT", "65536")
	if _, err := loadConfig(); err == nil {
		t.Fatal("invalid metrics port expected error")
	}
	// Derived default ports above 65535 are ignored when features are off.
	devClearEnv(t)
	t.Setenv("SERV_PORT", "65535")
	if _, err := loadConfig(); err != nil {
		t.Fatalf("port 65535 with disabled features error: %v", err)
	}
}

func TestDevIsLoopback(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1": true, "::1": true, "[::1]": true, "localhost": true, "LOCALHOST": true,
		"0.0.0.0": false, "10.0.0.1": false, "": false, "bad": false, "127.0.0.2": true,
	}
	for host, want := range cases {
		if got := isLoopback(host); got != want {
			t.Fatalf("isLoopback(%q) = %v, want %v", host, got, want)
		}
	}
}

func devWriteTLSFiles(t *testing.T) (certPath, keyPath, caPath string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "dev-server"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	dir := t.TempDir()
	certPath = filepath.Join(dir, "server.crt")
	keyPath = filepath.Join(dir, "server.key")
	caPath = filepath.Join(dir, "ca.crt")
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		t.Fatalf("write cert: %v", err)
	}
	if err := os.WriteFile(caPath, certPEM, 0o600); err != nil {
		t.Fatalf("write ca: %v", err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	return certPath, keyPath, caPath
}

func TestDevConfigTLSValidation(t *testing.T) {
	devClearEnv(t)
	t.Setenv("SERV_TLS_OPEN", "true")
	if _, err := loadConfig(); err == nil {
		t.Fatal("TLS open without cert/key expected error")
	}

	devClearEnv(t)
	certPath, keyPath, caPath := devWriteTLSFiles(t)
	t.Setenv("SERV_TLS_OPEN", "true")
	t.Setenv("SERV_TLS_CERT", certPath)
	t.Setenv("SERV_TLS_KEY", keyPath)
	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("valid TLS config error: %v", err)
	}
	if cfg.TLS == nil || cfg.TLS.MinVersion != tls.VersionTLS12 || cfg.TLS.ClientAuth != tls.NoClientCert {
		t.Fatalf("TLS config = %#v", cfg.TLS)
	}

	devClearEnv(t)
	t.Setenv("SERV_TLS_OPEN", "true")
	t.Setenv("SERV_TLS_CERT", certPath)
	t.Setenv("SERV_TLS_KEY", keyPath)
	t.Setenv("SERV_TLS_CLIENT_AUTH", "true")
	if _, err := loadConfig(); err == nil {
		t.Fatal("client auth without CA expected error")
	}

	devClearEnv(t)
	t.Setenv("SERV_TLS_OPEN", "true")
	t.Setenv("SERV_TLS_CERT", certPath)
	t.Setenv("SERV_TLS_KEY", keyPath)
	t.Setenv("SERV_TLS_CLIENT_AUTH", "true")
	t.Setenv("SERV_TLS_CA", caPath)
	cfg, err = loadConfig()
	if err != nil {
		t.Fatalf("mTLS config error: %v", err)
	}
	if cfg.TLS.ClientAuth != tls.RequireAndVerifyClientCert || cfg.TLS.ClientCAs == nil {
		t.Fatalf("mTLS config = %#v", cfg.TLS)
	}

	devClearEnv(t)
	t.Setenv("SERV_TLS_OPEN", "true")
	t.Setenv("SERV_TLS_CERT", filepath.Join(t.TempDir(), "missing.crt"))
	t.Setenv("SERV_TLS_KEY", keyPath)
	if _, err := loadConfig(); err == nil {
		t.Fatal("missing cert file expected error")
	}

	devClearEnv(t)
	badCA := filepath.Join(t.TempDir(), "bad-ca.crt")
	if err := os.WriteFile(badCA, []byte("not a pem"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SERV_TLS_OPEN", "true")
	t.Setenv("SERV_TLS_CERT", certPath)
	t.Setenv("SERV_TLS_KEY", keyPath)
	t.Setenv("SERV_TLS_CA", badCA)
	if _, err := loadConfig(); err == nil {
		t.Fatal("invalid CA PEM expected error")
	}
}

func TestDevConfigAuthToken(t *testing.T) {
	devClearEnv(t)
	cfg, err := loadConfig()
	if err != nil {
		t.Fatalf("loadConfig defaults error: %v", err)
	}
	if cfg.AuthToken != "" {
		t.Fatalf("default AuthToken = %q, want empty", cfg.AuthToken)
	}

	t.Setenv("SERV_AUTH_TOKEN", "dev-serv-token")
	cfg, err = loadConfig()
	if err != nil {
		t.Fatalf("loadConfig with token error: %v", err)
	}
	if cfg.AuthToken != "dev-serv-token" {
		t.Fatalf("AuthToken = %q, want dev-serv-token", cfg.AuthToken)
	}
}

func TestDevParseInt64Helper(t *testing.T) {
	if v, ok := parseInt64(" 42 "); !ok || v != 42 {
		t.Fatalf("parseInt64 = %d, %v", v, ok)
	}
	if _, ok := parseInt64("x"); ok {
		t.Fatal("parseInt64 invalid should fail")
	}
	if got := parseEndpoints(""); got != nil {
		t.Fatalf("parseEndpoints empty = %#v", got)
	}
}
