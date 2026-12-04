package main

import (
	"embed"
	"log"
	"net/http"

	"github.com/octetworks/particle"
	"github.com/octetworks/particle/example/module"
)

//go:embed config/main.ptc
var configFS embed.FS

func main() {
	httpModule := module.NewHTTP()
	cacheModule := module.NewCache()
	jsonModule := module.NewJSON()
	logModule := module.NewLog()

	compiler := particle.NewCompiler(configFS, "config/main.ptc")

	err := compiler.RegisterModules(
		httpModule,
		cacheModule,
		jsonModule,
		logModule,
	)
	if err != nil {
		log.Fatal(err)
	}

	program, err := compiler.Compile()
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
