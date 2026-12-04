# HTTP message service

A runnable Particle example: the Go host provides `http`, `cache`, `json`, and
`log` modules, while `config/main.ptc` configures the routes and callbacks.

The host modules live in [`module`](module):

- `module/http.go` — server, routes, request/response wrappers;
- `module/cache.go` — in-memory message cache;
- `module/json.go` — JSON decoding;
- `module/log.go` — logging;
- `config/main.ptc` — Particle configuration.

## Run

```sh
go run ./example
```

The server listens on `127.0.0.1:8080`.

## Try it

Store a JSON message:

```sh
curl -i -X POST http://127.0.0.1:8080/messages \
  -H 'Content-Type: application/json' \
  -d '{"text":"hello"}'
```

```text
HTTP/1.1 201 Created
Content-Type: application/json

{"id":"1"}
```

Read it back:

```sh
curl http://127.0.0.1:8080/messages/1
```

```json
{
  "text": "hello"
}
```

Unknown ids return `404`, and invalid JSON returns `400`. The callbacks use
`return;` after writing those responses. A callback can use `return err;` to
pass an unhandled error to the Go HTTP adapter, which logs it and responds with
`500` if no response has been written.
