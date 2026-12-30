package server

import (
	"github.com/kovey/cli-go/v2/app"
	"github.com/kovey/debug-go/debug"
)

// Run builds the CLI application around e and runs it.
func Run(e EventInterface) {
	appName := "kom"
	if e != nil {
		if name := e.AppName(); name != "" {
			appName = name
		}
	}

	serv := newServer(e)
	cli := app.New(appName)
	cli.SetServ(serv)
	if err := cli.Run(); err != nil {
		debug.Erro(err.Error())
	}
}
