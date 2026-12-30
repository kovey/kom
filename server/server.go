package server

import (
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kovey/cli-go/v2/app"
	"github.com/kovey/cli-go/v2/util"
	"github.com/kovey/debug-go/debug"
)

const (
	commandCreate = "create"
	argPath       = "path"
)

type server struct {
	*app.ServBase
	e            EventInterface
	cfg          *serverConfig
	pprof        *http.Server
	httpServers  []*http.Server
	ready        atomic.Bool
	healthy      atomic.Bool
	shutdownOnce sync.Once
	registered   bool
}

func newServer(e EventInterface) *server {
	s := &server{ServBase: &app.ServBase{}, e: e}
	s.healthy.Store(true)
	return s
}

func (s *server) Flag(a app.AppInterface) error {
	a.FlagArg(commandCreate, "create config file .env")
	a.FlagLong(argPath, util.RunDir(), app.TypeString, ".env file path created", commandCreate)
	if s.e == nil {
		return nil
	}
	return s.e.OnFlag(a)
}

func (s *server) Init(a app.AppInterface) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	s.cfg = cfg

	if cfg.TimeZone != nil && time.Local != cfg.TimeZone {
		time.Local = cfg.TimeZone
	}
	if cfg.DebugFormat == "json" {
		debug.UseJsonFormat()
	}
	if s.e != nil && a != nil {
		s.e.SetName(a.Name())
	}
	return nil
}

func (s *server) Run(a app.AppInterface) error {
	method, err := a.Arg(0, app.TypeString)
	if err != nil || method == nil {
		return s.start(a)
	}

	command := method.String()
	switch command {
	case commandCreate:
		return s.runCreate(a)
	case app.CommandStart, "":
		return s.start(a)
	default:
		return fmt.Errorf("unknown command: %s", command)
	}
}

func (s *server) runCreate(a app.AppInterface) error {
	if s.e == nil {
		return errors.New("no event implementation: create config failed")
	}

	flag, err := a.Get(commandCreate, argPath)
	if err != nil {
		return err
	}
	if flag == nil {
		return fmt.Errorf("flag[%s->%s] not found", commandCreate, argPath)
	}
	return s.e.CreateConfig(flag.String())
}

// Usage delegates to the event when it provides custom usage output.
func (s *server) Usage() {
	if s.e == nil || !s.e.Usage() {
		s.ServBase.Usage()
	}
}

// Version delegates to the event when it reports a version.
func (s *server) Version() string {
	if s.e != nil {
		if version := s.e.Version(); version != "" {
			return version
		}
	}
	return s.ServBase.Version()
}

// Author delegates to the event when it reports an author.
func (s *server) Author() string {
	if s.e != nil {
		if author := s.e.Author(); author != "" {
			return author
		}
	}
	return s.ServBase.Author()
}

// Ready reports whether the server has finished starting up.
func (s *server) Ready(app.AppInterface) error {
	if !s.ready.Load() {
		return errors.New("service is not ready")
	}
	return nil
}

// Health reports whether the server is not shutting down.
func (s *server) Health(app.AppInterface) error {
	if !s.healthy.Load() {
		return errors.New("service is shutting down")
	}
	return nil
}
