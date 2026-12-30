package server

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/kovey/cli-go/v2/app"
	"github.com/kovey/cli-go/v2/env"
)

// EventInterface is implemented by applications to hook into the server
// lifecycle.
type EventInterface interface {
	OnFlag(app.AppInterface) error
	OnBefore(app.AppInterface) error
	OnRun(app.AppInterface) error
	OnAfter(app.AppInterface) error
	CreateConfig(path string) error
	Usage() bool
	SetName(name string)
	AppName() string
	Version() string
	Author() string
}

// ShutdownHook is an optional interface called once during shutdown.
type ShutdownHook interface {
	OnShutdown()
}

// EventBase provides default no-op event hooks.
type EventBase struct {
	name string
}

var (
	_ EventInterface = (*EventBase)(nil)
	_ ShutdownHook   = (*EventBase)(nil)
)

const defaultConfigContent = `# kom config
APP_NAME = kom
APP_TIME_ZONE = UTC
DEBUG_LEVEL = info
DEBUG_SHOW_FILE = 1
DEBUG_FORMAT = text
DEBUG_ASYNC_OPEN = Off
LOG_DIR =
LOG_MAX = 1024

SERV_HOST = 0.0.0.0
SERV_PORT = 8081
SERV_TTL = 10
SERV_NAME = kom
SERV_GROUP = default
SERV_WEIGHT = 1
SERV_VERSION = 1.0.0

APP_ETCD_OPEN = false
ETCD_ENDPOINTS = 127.0.0.1:2379
ETCD_TIMEOUT = 30
ETCD_NAMESPACE = default

# debug endpoints are disabled and loopback-bound by default
APP_PPROF_OPEN = false
APP_PPROF_HOST = 127.0.0.1
APP_TEST_OPEN = false
APP_TEST_HOST = 127.0.0.1
SERV_METRICS_OPEN = false
SERV_METRICS_HOST = 127.0.0.1
APP_ADMIN_TOKEN =
SERV_TLS_OPEN = false
SERV_REFLECTION_OPEN = false
`

// SetName records the running application name.
func (s *EventBase) SetName(name string) {
	s.name = name
}

// OnFlag is a no-op hook.
func (s *EventBase) OnFlag(app.AppInterface) error {
	return nil
}

// OnBefore is a no-op hook.
func (s *EventBase) OnBefore(app.AppInterface) error {
	return nil
}

// OnRun is a no-op hook.
func (s *EventBase) OnRun(app.AppInterface) error {
	return nil
}

// OnAfter is a no-op hook.
func (s *EventBase) OnAfter(app.AppInterface) error {
	return nil
}

// OnShutdown is a no-op hook.
func (s *EventBase) OnShutdown() {
}

// CreateConfig writes a default configuration file at path.
func (s *EventBase) CreateConfig(path string) error {
	if path == "" {
		return errors.New("config path is empty")
	}
	target := path
	if info, err := os.Stat(target); err == nil && info.IsDir() {
		target = filepath.Join(target, ".env")
	}
	return os.WriteFile(target, []byte(defaultConfigContent), 0o644)
}

// Usage reports whether the event provides custom usage output.
func (s *EventBase) Usage() bool {
	return false
}

// AppName returns APP_NAME from the environment.
func (s *EventBase) AppName() string {
	return os.Getenv(env.APP_NAME)
}

// Version returns an empty version by default.
func (s *EventBase) Version() string {
	return ""
}

// Author returns an empty author by default.
func (s *EventBase) Author() string {
	return ""
}
