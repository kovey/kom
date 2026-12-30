package internal

import (
	"github.com/kovey/cli-go/v2/env"
	"github.com/kovey/debug-go/debug"
	"github.com/kovey/kom"
)

const (
	defaultSERVPort = 8081
	adminPortOffset = 10000
)

// Run starts the admin console on 127.0.0.1:SERV_PORT+10000 for compatibility
// with the previous launch helper.
func Run(s *Serv) {
	port, err := env.GetInt(kom.SERV_PORT)
	if err != nil || port <= 0 {
		port = defaultSERVPort
	}

	if _, err := StartAdmin(s, AdminOptions{Host: defaultHost, Port: port + adminPortOffset}); err != nil {
		debug.Erro("start admin server failure: %s", err)
	}
}
