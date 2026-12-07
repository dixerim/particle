# Hot-reload HTTP server

A runnable Particle example: the Go host provides `http` and `log` modules,
while `config/main.ptc` configures a single route. Saving the configuration
recompiles the script and swaps the routes without restarting the process.

This is a demonstration of host integration, not part of the supported
compatibility surface.

The host lives in [`main.go`](main.go), [`watch`](watch), and [`module`](module),
and the configuration in [`config/main.ptc`](config/main.ptc):

- `main.go` — the hot reload itself: compile, configure, commit;
- `watch` — emits an event on a channel when the file changes;
- `module/http.go` — server with an atomically replaceable route table;
- `module/log.go` — logging;
- `config/main.ptc` — Particle configuration with one route.

## Run

From the repository root:

```sh
go run ./example/hotreload
```

The server listens on `127.0.0.1:8080` and reads
`example/hotreload/config/main.ptc`.

## Try it

```sh
curl http://127.0.0.1:8080/hello
```

```json
{"message":"hello"}
```

Now edit `config/main.ptc` and add a second route below the existing one:

```ptc
server.Get("/bye", func(request, response) {
    response.Json({"message": "bye"});
});
```

Save the file. The host logs:

```text
configuration reloaded
```

The new route is live, and the old one still works:

```sh
curl http://127.0.0.1:8080/bye
curl http://127.0.0.1:8080/hello
```

## How it works

`main()` performs the initial configuration explicitly:

1. compile `config/main.ptc`;
2. run it with the `http` and `log` module instances;
3. call `httpModule.Init()` to apply the configuration.

`http.Server(...)` creates a server with its own address and route table. The
module keeps servers keyed by address and can create any number of them.

For every file event the loop compiles and configures the script again, then
calls `httpModule.Init()`. Init stops removed servers, publishes updated
routes and starts added servers. If compilation or configuration fails, Init is not
called and the live routes keep working.

The `watch` package is only the trigger: it sends an event to
`watcher.Events()` when `config/main.ptc` changes, and `main()` runs the reload
steps for every event.

