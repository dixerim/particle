package main

import (
	"log"
	"os"

	"github.com/octetworks/particle"
	"github.com/octetworks/particle/example/hotreload/module"
	"github.com/octetworks/particle/example/hotreload/watch"
)

func main() {
	// Initialization.
	compiler := particle.NewCompiler()

	httpModule := module.NewHTTP()
	logModule := module.NewLog()

	if err := compiler.RegisterModules(httpModule, logModule); err != nil {
		log.Fatal(err)
	}

	program, err := compiler.Compile(os.DirFS("example/hotreload/config"), "main.ptc")
	if err != nil {
		log.Fatal(err)
	}

	if err = program.Configure(); err != nil {
		log.Fatal(err)
	}

	if err = httpModule.Init(); err != nil {
		log.Fatal(err)
	}

	watcher := watch.New("example/hotreload/config/main.ptc")

	log.Printf("watching example/hotreload/config/main.ptc for changes")

	go watcher.Run()

	// Reload.
	for range watcher.Events() {
		program, err = compiler.Compile(os.DirFS("example/hotreload/config"), "main.ptc")
		if err != nil {
			log.Printf("reload failed: %v", err)

			continue
		}

		if err = program.Configure(); err != nil {
			log.Printf("reload failed: %v", err)

			continue
		}

		if err = httpModule.Init(); err != nil {
			log.Printf("reload failed: %v", err)

			continue
		}

		log.Printf("configuration reloaded")
	}
}
