package main

import (
	"embed"
	"log"
	"net/http"

	"github.com/octetworks/particle"
	"github.com/octetworks/particle/example/http/module"
)

//go:embed config/main.ptc
var configFS embed.FS

func main() {
	compiler := particle.NewCompiler()

	httpModule := module.NewHTTP()
	cacheModule := module.NewCache()
	jsonModule := module.NewJSON()
	logModule := module.NewLog()

	err := compiler.RegisterModules(
		httpModule,
		cacheModule,
		jsonModule,
		logModule,
	)
	if err != nil {
		log.Fatal(err)
	}

	program, err := compiler.Compile(configFS, "config/main.ptc")
	if err != nil {
		log.Fatal(err)
	}

	if err = program.Configure(); err != nil {
		log.Fatal(err)
	}

	server := httpModule.Server()
	if server == nil {
		log.Fatal("http.Server was not configured")
	}

	log.Printf("listening on http://%s", server.Address())

	if err = http.ListenAndServe(server.Address(), server.Handler()); err != nil {
		log.Fatal(err)
	}
}
