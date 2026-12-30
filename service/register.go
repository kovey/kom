package service

import (
	"errors"

	"github.com/kovey/discovery/etcd"
	"github.com/kovey/discovery/krpc"
	"github.com/kovey/discovery/register"
)

// RegisterToCenter registers the local instance in etcd.
func RegisterToCenter(conf etcd.Config, ttl int64, listen *krpc.Local) error {
	if listen == nil {
		return errors.New("local instance is nil")
	}

	register.Init(conf)
	if err := register.Register(listen.Instance(), ttl); err != nil {
		return err
	}

	stateMu.Lock()
	registered = true
	deregistered = false
	stateMu.Unlock()
	return nil
}

// Shutdown deregisters from etcd. It is idempotent and returns nil when not
// registered or already deregistered.
func Shutdown() error {
	stateMu.Lock()
	shouldCall := registered && !deregistered
	if shouldCall {
		deregistered = true
	}
	stateMu.Unlock()

	if !shouldCall {
		return nil
	}
	registerShutdown()
	return nil
}

var registerShutdown = register.Shutdown
