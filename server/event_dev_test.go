package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kovey/cli-go/v2/app"
	"github.com/kovey/debug-go/debug"
)

type devOrder struct {
	mu    sync.Mutex
	items []string
}

func (o *devOrder) add(item string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.items = append(o.items, item)
}

func (o *devOrder) list() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	res := make([]string, len(o.items))
	copy(res, o.items)
	return res
}

func (o *devOrder) index(item string) int {
	for i, v := range o.list() {
		if v == item {
			return i
		}
	}
	return -1
}

func (o *devOrder) count(item string) int {
	n := 0
	for _, v := range o.list() {
		if v == item {
			n++
		}
	}
	return n
}

type devEvent struct {
	EventBase
	order      *devOrder
	onFlag     func(app.AppInterface) error
	beforeErr  error
	afterErr   error
	runErr     error
	createFn   func(string) error
	usage      bool
	version    string
	author     string
	onShutdown func()
}

func (e *devEvent) OnFlag(a app.AppInterface) error {
	if e.order != nil {
		e.order.add("flag")
	}
	if e.onFlag != nil {
		return e.onFlag(a)
	}
	return nil
}

func (e *devEvent) OnBefore(a app.AppInterface) error {
	if e.order != nil {
		e.order.add("before")
	}
	return e.beforeErr
}

func (e *devEvent) OnAfter(a app.AppInterface) error {
	if e.order != nil {
		e.order.add("after")
	}
	return e.afterErr
}

func (e *devEvent) OnRun(a app.AppInterface) error {
	if e.order != nil {
		e.order.add("run")
	}
	return e.runErr
}

func (e *devEvent) OnShutdown() {
	if e.order != nil {
		e.order.add("onshutdown")
	}
	if e.onShutdown != nil {
		e.onShutdown()
	}
}

func (e *devEvent) CreateConfig(path string) error {
	if e.order != nil {
		e.order.add("create")
	}
	if e.createFn != nil {
		return e.createFn(path)
	}
	return e.EventBase.CreateConfig(path)
}

func (e *devEvent) Usage() bool     { return e.usage }
func (e *devEvent) Version() string { return e.version }
func (e *devEvent) Author() string  { return e.author }

func TestDevEventBase(t *testing.T) {
	var _ EventInterface = (*EventBase)(nil)
	var _ ShutdownHook = (*EventBase)(nil)

	base := &EventBase{}
	base.SetName("named")
	if err := base.OnFlag(nil); err != nil {
		t.Fatalf("OnFlag = %v", err)
	}
	if err := base.OnBefore(nil); err != nil {
		t.Fatalf("OnBefore = %v", err)
	}
	if err := base.OnAfter(nil); err != nil {
		t.Fatalf("OnAfter = %v", err)
	}
	if err := base.OnRun(nil); err != nil {
		t.Fatalf("OnRun = %v", err)
	}
	base.OnShutdown()
	if base.Usage() {
		t.Fatal("Usage default should be false")
	}
	if base.Version() != "" || base.Author() != "" {
		t.Fatal("Version/Author default should be empty")
	}
	t.Setenv("APP_NAME", "dev-app")
	if base.AppName() != "dev-app" {
		t.Fatalf("AppName = %q", base.AppName())
	}

	target := filepath.Join(t.TempDir(), "dev.env")
	if err := base.CreateConfig(target); err != nil {
		t.Fatalf("CreateConfig file error: %v", err)
	}
	data, err := os.ReadFile(target)
	if err != nil || len(data) == 0 {
		t.Fatalf("config file missing/empty: %v", err)
	}
	dir := t.TempDir()
	if err := base.CreateConfig(dir); err != nil {
		t.Fatalf("CreateConfig dir error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".env")); err != nil {
		t.Fatalf("config file not written in dir: %v", err)
	}
	if err := base.CreateConfig(""); err == nil {
		t.Fatal("CreateConfig empty path expected error")
	}
}

func TestDevRunCreateNilEvent(t *testing.T) {
	devClearEnv(t)
	cli := app.New("devapp", app.WithoutEnv())
	cli.SetServ(newServer(nil))
	err := cli.RunContext(context.Background(), []string{"create"})
	if err == nil || !strings.Contains(err.Error(), "no event implementation") {
		t.Fatalf("create nil event err = %v", err)
	}
}

func TestDevRunCreateWithEvent(t *testing.T) {
	devClearEnv(t)
	target := filepath.Join(t.TempDir(), "created.env")
	order := &devOrder{}
	ev := &devEvent{
		order: order,
		createFn: func(path string) error {
			return os.WriteFile(path, []byte("APP_NAME = dev\n"), 0o600)
		},
	}
	s := newServer(ev)
	cli := app.New("devapp", app.WithoutEnv())
	cli.SetServ(s)
	err := cli.RunContext(context.Background(), []string{"create", "--path=" + target})
	if err != nil {
		t.Fatalf("create command error: %v", err)
	}
	data, err := os.ReadFile(target)
	if err != nil || !strings.Contains(string(data), "dev") {
		t.Fatalf("created config = %q, err=%v", data, err)
	}
	if order.count("create") != 1 {
		t.Fatalf("create calls = %d, want 1", order.count("create"))
	}
	if order.index("flag") < 0 {
		t.Fatalf("OnFlag not called: %v", order.list())
	}
}

func TestDevRunCreateDefaultPathUsesRunDir(t *testing.T) {
	devClearEnv(t)
	var gotPath string
	ev := &devEvent{createFn: func(path string) error {
		gotPath = path
		return nil
	}}
	cli := app.New("devapp", app.WithoutEnv())
	cli.SetServ(newServer(ev))
	if err := cli.RunContext(context.Background(), []string{"create"}); err != nil {
		t.Fatalf("create default path error: %v", err)
	}
	if gotPath == "" {
		t.Fatal("create path empty")
	}
}

func TestDevRunUnknownCommand(t *testing.T) {
	devClearEnv(t)
	order := &devOrder{}
	ev := &devEvent{
		order: order,
		onFlag: func(a app.AppInterface) error {
			a.FlagArg("bogus-cmd", "unknown test command")
			return nil
		},
	}
	s := newServer(ev)
	cli := app.New("devapp", app.WithoutEnv())
	cli.SetServ(s)
	err := cli.RunContext(context.Background(), []string{"bogus-cmd"})
	if err == nil || !strings.Contains(err.Error(), "unknown command: bogus-cmd") {
		t.Fatalf("unknown command err = %v", err)
	}
	if s.ready.Load() {
		t.Fatal("unknown command must not mark server ready")
	}
	if order.index("before") >= 0 {
		t.Fatalf("unknown command must not start server: %v", order.list())
	}
}

func TestDevServerFlagRegistration(t *testing.T) {
	devClearEnv(t)
	order := &devOrder{}
	ev := &devEvent{order: order}
	cli := app.New("devapp", app.WithoutEnv())
	s := newServer(ev)
	if err := s.Flag(cli); err != nil {
		t.Fatalf("Flag error: %v", err)
	}
	if _, err := cli.Get("create"); err != nil {
		t.Fatalf("create flag missing: %v", err)
	}
	if _, err := cli.Get("create", "path"); err != nil {
		t.Fatalf("path flag missing: %v", err)
	}
	if order.count("flag") != 1 {
		t.Fatalf("OnFlag calls = %d", order.count("flag"))
	}

	// nil event still registers flags without error.
	cli2 := app.New("devapp2", app.WithoutEnv())
	if err := newServer(nil).Flag(cli2); err != nil {
		t.Fatalf("nil event Flag error: %v", err)
	}
	if _, err := cli2.Get("create"); err != nil {
		t.Fatalf("create flag missing for nil event: %v", err)
	}
}

func TestDevServerDelegationMethods(t *testing.T) {
	ev := &devEvent{usage: true, version: "v2", author: "dev"}
	s := newServer(ev)
	s.Usage()
	if s.Version() != "v2" || s.Author() != "dev" {
		t.Fatalf("delegation = %q/%q", s.Version(), s.Author())
	}
	if err := s.Ready(nil); err == nil {
		t.Fatal("Ready should error before ready")
	}
	if err := s.Health(nil); err != nil {
		t.Fatalf("Health should pass initially: %v", err)
	}
	s.ready.Store(true)
	if err := s.Ready(nil); err != nil {
		t.Fatalf("Ready after ready flag: %v", err)
	}
	s.healthy.Store(false)
	if err := s.Health(nil); err == nil {
		t.Fatal("Health should error after shutdown")
	}

	// Empty event falls back to ServBase values.
	empty := &devEvent{}
	s2 := newServer(empty)
	s2.Usage()
	if s2.Version() == "" || s2.Author() == "" {
		t.Fatalf("default version/author = %q/%q", s2.Version(), s2.Author())
	}
	s3 := newServer(nil)
	s3.Usage()
	if s3.Version() == "" || s3.Author() == "" {
		t.Fatalf("nil event version/author = %q/%q", s3.Version(), s3.Author())
	}
}

func TestDevServerInitConfig(t *testing.T) {
	devClearEnv(t)
	cli := app.New("devapp", app.WithoutEnv())
	ev := &devEvent{}
	s := newServer(ev)
	if err := s.Init(cli); err != nil {
		t.Fatalf("Init error: %v", err)
	}
	if s.cfg == nil || s.cfg.Port != 8081 {
		t.Fatalf("cfg = %+v", s.cfg)
	}
	if time.Local != time.UTC {
		t.Fatalf("time.Local = %v, want UTC", time.Local)
	}

	t.Setenv("DEBUG_FORMAT", "json")
	s2 := newServer(nil)
	if err := s2.Init(cli); err != nil {
		t.Fatalf("Init json error: %v", err)
	}
	if !debug.FormatIsJson() {
		t.Fatal("DEBUG_FORMAT=json did not enable json logging")
	}

	t.Setenv("SERV_PORT", "0")
	s3 := newServer(nil)
	if err := s3.Init(cli); err == nil {
		t.Fatal("Init with invalid port expected error")
	}
	if s3.cfg != nil {
		t.Fatal("failed Init should not set cfg")
	}
}

func TestDevShutdownHookOrderAndIdempotency(t *testing.T) {
	order := &devOrder{}
	ev := &devEvent{order: order}
	s := newServer(ev)
	s.cfg = &serverConfig{ShutdownTimeout: 2 * time.Second}

	oldDereg, oldGraceful := deregisterCenter, gracefulStop
	defer func() {
		deregisterCenter = oldDereg
		gracefulStop = oldGraceful
	}()
	deregisterCenter = func() error {
		order.add("deregister")
		return errors.New("deregister err")
	}
	gracefulStop = func(timeout time.Duration) {
		order.add("graceful")
	}

	s.shutdown()
	s.shutdown()
	items := order.list()
	if len(items) != 3 || items[0] != "deregister" || items[1] != "graceful" || items[2] != "onshutdown" {
		t.Fatalf("shutdown order = %v", items)
	}
	if s.ready.Load() || s.healthy.Load() {
		t.Fatal("shutdown flags not cleared")
	}
	if err := s.Ready(nil); err == nil {
		t.Fatal("Ready after shutdown should error")
	}
	if err := s.Health(nil); err == nil {
		t.Fatal("Health after shutdown should error")
	}
	if len(order.list()) != 3 {
		t.Fatalf("shutdown not idempotent: %v", order.list())
	}
}
