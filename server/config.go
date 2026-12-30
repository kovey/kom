package server

import (
	"crypto/tls"
	"time"

	"github.com/kovey/cli-go/v2/env"
	"github.com/kovey/kom"
)

const (
	envAdminToken      = "APP_ADMIN_TOKEN"
	envPprofHost       = "APP_PPROF_HOST"
	envPprofPort       = "APP_PPROF_PORT"
	envTestHost        = "APP_TEST_HOST"
	envTestPort        = "APP_TEST_PORT"
	envTestBodyLimit   = "APP_TEST_BODY_LIMIT"
	envMetricsOpen     = "SERV_METRICS_OPEN"
	envMetricsHost     = "SERV_METRICS_HOST"
	envMetricsPort     = "SERV_METRICS_PORT"
	envMetricsToken    = "SERV_METRICS_TOKEN"
	envTLSCert         = "SERV_TLS_CERT"
	envTLSKey          = "SERV_TLS_KEY"
	envTLSCA           = "SERV_TLS_CA"
	envTLSClientAuth   = "SERV_TLS_CLIENT_AUTH"
	envMaxRecvSize     = "SERV_MAX_RECV_SIZE"
	envMaxSendSize     = "SERV_MAX_SEND_SIZE"
	envRequestTimeout  = "SERV_REQUEST_TIMEOUT"
	envShutdownTimeout = "SERV_SHUTDOWN_TIMEOUT"
	envRateLimitQPS    = "SERV_RATE_LIMIT_QPS"
	envMaxInflight     = "SERV_MAX_INFLIGHT"
	envAuthToken       = "SERV_AUTH_TOKEN"
	envLogPayload      = "SERV_LOG_PAYLOAD"
	envLogMaxBody      = "SERV_LOG_MAX_BODY"
)

const (
	defaultHost               = "0.0.0.0"
	defaultPort               = 8081
	defaultName               = "kom"
	defaultGroup              = "default"
	defaultVersion            = "dev"
	defaultWeight             = 1
	defaultTTL                = 10
	defaultEtcdTimeout        = 30
	defaultEtcdNamespace      = "default"
	defaultMaxMsgSize         = 4 << 20
	defaultRequestTimeout     = 10
	defaultShutdownTimeoutSec = 15
	defaultLogMaxBody         = 1024
	defaultTestBodyLimit      = 1 << 20
	portOffsetPprof           = 10001
	portOffsetTest            = 10000
	portOffsetMetrics         = 10002
)

type serverConfig struct {
	Host            string
	Port            int
	Name            string
	Group           string
	Version         string
	Weight          int
	TTL             int
	TimeZone        *time.Location
	DebugFormat     string
	EtcdOpen        bool
	Endpoints       []string
	EtcdTimeout     int
	EtcdUsername    string
	EtcdPassword    string
	EtcdNamespace   string
	PprofOpen       bool
	PprofHost       string
	PprofPort       int
	TestOpen        bool
	TestHost        string
	TestPort        int
	AdminToken      string
	AuthToken       string
	MetricsOpen     bool
	MetricsHost     string
	MetricsPort     int
	MetricsToken    string
	TLS             *tls.Config
	MaxRecvMsgSize  int
	MaxSendMsgSize  int
	RequestTimeout  time.Duration
	ShutdownTimeout time.Duration
	RateLimitQPS    float64
	MaxInflight     int
	Reflection      bool
	LogPayload      bool
	LogMaxBody      int
	TestBodyLimit   int64
}

func envStr(key, fallback string) string {
	if value, err := env.Get(key); err == nil && value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if value, err := env.GetInt(key); err == nil {
		return value
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	if value, err := env.GetBool(key); err == nil {
		return value
	}
	return fallback
}

func envFloat64(key string, fallback float64) float64 {
	if value, err := env.GetFloat(key); err == nil {
		return value
	}
	return fallback
}

func envInt64(key string, fallback int64) int64 {
	if value, err := env.Get(key); err == nil {
		if parsed, ok := parseInt64(value); ok {
			return parsed
		}
	}
	return fallback
}

// loadConfig parses and validates all environment configuration.
func loadConfig() (*serverConfig, error) {
	cfg := &serverConfig{
		Host:           envStr(kom.SERV_HOST, defaultHost),
		Port:           envInt(kom.SERV_PORT, defaultPort),
		Name:           envStr(kom.SERV_NAME, defaultName),
		Group:          envStr(kom.SERV_GROUP, defaultGroup),
		Version:        envStr(kom.SERV_VERSION, defaultVersion),
		Weight:         envInt(kom.SERV_WEIGHT, defaultWeight),
		TTL:            envInt(kom.SERV_TTL, defaultTTL),
		DebugFormat:    envStr(kom.DEBUG_FORMAT, ""),
		EtcdOpen:       envBool(kom.APP_ETCD_OPEN, false),
		EtcdTimeout:    envInt(kom.ETCD_TIMEOUT, defaultEtcdTimeout),
		EtcdUsername:   envStr(kom.ETCD_USERNAME, ""),
		EtcdPassword:   envStr(kom.ETCD_PASSWORD, ""),
		EtcdNamespace:  envStr(kom.ETCD_NAMESPACE, defaultEtcdNamespace),
		PprofOpen:      envBool(kom.APP_PPROF_OPEN, false),
		PprofHost:      envStr(envPprofHost, "127.0.0.1"),
		TestOpen:       envBool(kom.APP_TEST_OPEN, false),
		TestHost:       envStr(envTestHost, "127.0.0.1"),
		AdminToken:     envStr(envAdminToken, ""),
		AuthToken:      envStr(envAuthToken, ""),
		MetricsOpen:    envBool(envMetricsOpen, false),
		MetricsHost:    envStr(envMetricsHost, "127.0.0.1"),
		MetricsToken:   envStr(envMetricsToken, ""),
		MaxRecvMsgSize: envInt(envMaxRecvSize, defaultMaxMsgSize),
		MaxSendMsgSize: envInt(envMaxSendSize, defaultMaxMsgSize),
		RateLimitQPS:   envFloat64(envRateLimitQPS, 0),
		MaxInflight:    envInt(envMaxInflight, 0),
		Reflection:     envBool(kom.SERV_REFLECTION_OPEN, false),
		LogPayload:     envBool(envLogPayload, false),
		LogMaxBody:     envInt(envLogMaxBody, defaultLogMaxBody),
		TestBodyLimit:  envInt64(envTestBodyLimit, defaultTestBodyLimit),
	}

	if err := cfg.validateBase(); err != nil {
		return nil, err
	}
	if err := cfg.applyDerived(); err != nil {
		return nil, err
	}

	cfg.MaxRecvMsgSize = fallbackPositive(cfg.MaxRecvMsgSize, defaultMaxMsgSize)
	cfg.MaxSendMsgSize = fallbackPositive(cfg.MaxSendMsgSize, defaultMaxMsgSize)
	cfg.LogMaxBody = fallbackPositive(cfg.LogMaxBody, defaultLogMaxBody)
	if cfg.TestBodyLimit <= 0 {
		cfg.TestBodyLimit = defaultTestBodyLimit
	}
	if cfg.RateLimitQPS < 0 {
		cfg.RateLimitQPS = 0
	}
	if cfg.MaxInflight < 0 {
		cfg.MaxInflight = 0
	}

	tlsCfg, err := loadTLSConfig()
	if err != nil {
		return nil, err
	}
	cfg.TLS = tlsCfg
	return cfg, nil
}

func fallbackPositive(value, fallback int) int {
	if value <= 0 {
		return fallback
	}
	return value
}
