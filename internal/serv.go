package internal

import (
	"runtime"
	"sync"

	"github.com/kovey/kom/internal/meta"
)

// Serv holds the reflected service catalog rendered by the admin UI.
type Serv struct {
	mu      sync.RWMutex
	Structs []*meta.Struct
	Version string
}

// NewServ creates a Serv with the running Go version recorded.
func NewServ() *Serv {
	s := &Serv{Version: runtime.Version()}
	return s
}

// Register reflects and adds a service implementation.
func (s *Serv) Register(desc meta.ServiceInterface) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Structs = append(s.Structs, meta.NewStruct(desc))
}

// Get returns the service with the given name, if any.
func (s *Serv) Get(servName string) *meta.Struct {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, str := range s.Structs {
		if str.Name == servName {
			return str
		}
	}

	return nil
}

func (s *Serv) snapshot() *Serv {
	s.mu.RLock()
	defer s.mu.RUnlock()
	structs := make([]*meta.Struct, len(s.Structs))
	copy(structs, s.Structs)
	return &Serv{Structs: structs, Version: s.Version}
}
