package service

import (
	"github.com/kovey/kom/internal"
	"google.golang.org/grpc"
)

// ServiceInterface is implemented by generated gRPC service implementations.
type ServiceInterface interface {
	Desc() *grpc.ServiceDesc
}

// Base provides a default ServiceInterface implementation.
type Base struct {
	desc *grpc.ServiceDesc
}

// NewBase wraps a grpc.ServiceDesc.
func NewBase(desc *grpc.ServiceDesc) *Base {
	return &Base{desc: desc}
}

// Desc returns the wrapped service descriptor.
func (b *Base) Desc() *grpc.ServiceDesc {
	return b.desc
}

type services struct {
	svs   []ServiceInterface
	tests *internal.Serv
}

func newServices() *services {
	return &services{tests: internal.NewServ()}
}

func (s *services) add(sv ServiceInterface) {
	s.svs = append(s.svs, sv)
	s.tests.Register(sv)
}

var svs = newServices()

// Tests returns the reflected service catalog used by the admin console.
func Tests() *internal.Serv {
	stateMu.RLock()
	defer stateMu.RUnlock()
	return svs.tests
}
