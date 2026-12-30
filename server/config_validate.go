package server

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/kovey/kom"
)

func parseInt64(raw string) (int64, bool) {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

func validatePort(name string, port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("invalid %s[%d]: must be between 1 and 65535", name, port)
	}
	return nil
}

func (c *serverConfig) validateBase() error {
	if err := validatePort(kom.SERV_PORT, c.Port); err != nil {
		return err
	}
	if c.Weight < 0 {
		return fmt.Errorf("invalid %s[%d]: must be >= 0", kom.SERV_WEIGHT, c.Weight)
	}
	if c.TTL <= 0 {
		c.TTL = defaultTTL
	}
	if err := c.loadTimeZone(); err != nil {
		return err
	}
	c.Endpoints = parseEndpoints(envStr(kom.ETCD_ENDPOINTS, ""))
	if c.EtcdOpen {
		if len(c.Endpoints) == 0 {
			return fmt.Errorf("%s is enabled but %s is empty", kom.APP_ETCD_OPEN, kom.ETCD_ENDPOINTS)
		}
		if c.EtcdTimeout <= 0 {
			return fmt.Errorf("invalid %s[%d]: must be > 0 when %s is enabled", kom.ETCD_TIMEOUT, c.EtcdTimeout, kom.APP_ETCD_OPEN)
		}
	}

	reqTimeout := envInt(envRequestTimeout, defaultRequestTimeout)
	if reqTimeout <= 0 {
		reqTimeout = defaultRequestTimeout
	}
	c.RequestTimeout = time.Duration(reqTimeout) * time.Second

	shutdownTimeout := envInt(envShutdownTimeout, defaultShutdownTimeoutSec)
	if shutdownTimeout <= 0 {
		shutdownTimeout = defaultShutdownTimeoutSec
	}
	c.ShutdownTimeout = time.Duration(shutdownTimeout) * time.Second
	return nil
}

func (c *serverConfig) loadTimeZone() error {
	raw := envStr(kom.APP_TIME_ZONE, "")
	if raw == "" {
		c.TimeZone = time.UTC
		return nil
	}
	location, err := time.LoadLocation(raw)
	if err != nil {
		return fmt.Errorf("invalid %s[%s]: %w", kom.APP_TIME_ZONE, raw, err)
	}
	c.TimeZone = location
	return nil
}

func parseEndpoints(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	res := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			res = append(res, trimmed)
		}
	}
	return res
}

func (c *serverConfig) applyDerived() error {
	c.PprofPort = envInt(envPprofPort, c.Port+portOffsetPprof)
	c.TestPort = envInt(envTestPort, c.Port+portOffsetTest)
	c.MetricsPort = envInt(envMetricsPort, c.Port+portOffsetMetrics)
	if c.MetricsToken == "" {
		c.MetricsToken = c.AdminToken
	}

	if c.PprofOpen {
		if err := validatePort(envPprofPort, c.PprofPort); err != nil {
			return err
		}
		if !isLoopback(c.PprofHost) && c.AdminToken == "" {
			return fmt.Errorf("pprof bound to non-loopback host[%s] requires %s", c.PprofHost, envAdminToken)
		}
	}
	if c.TestOpen {
		if err := validatePort(envTestPort, c.TestPort); err != nil {
			return err
		}
		if !isLoopback(c.TestHost) && c.AdminToken == "" {
			return fmt.Errorf("admin console bound to non-loopback host[%s] requires %s", c.TestHost, envAdminToken)
		}
	}
	if c.MetricsOpen {
		if err := validatePort(envMetricsPort, c.MetricsPort); err != nil {
			return err
		}
		if !isLoopback(c.MetricsHost) && c.MetricsToken == "" {
			return fmt.Errorf("metrics bound to non-loopback host[%s] requires %s", c.MetricsHost, envMetricsToken)
		}
	}
	return nil
}

// isLoopback reports whether host refers to the local loopback interface.
func isLoopback(host string) bool {
	h := strings.TrimSpace(host)
	if h == "" {
		return false
	}
	if strings.EqualFold(h, "localhost") {
		return true
	}
	if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
		h = strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
	}
	ip := net.ParseIP(h)
	if ip == nil {
		return false
	}
	return ip.IsLoopback()
}
