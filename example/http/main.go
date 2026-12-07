package main

import (
	"embed"
	"log"
	"net/http"
	"time"

	"github.com/dixerim/particle"
	"github.com/dixerim/particle/example/http/module"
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

	httpServer := &http.Server{
		Addr:              server.Address(),
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	if err = httpServer.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
