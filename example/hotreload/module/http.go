package module

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dixerim/particle"
)

type httpRequest struct {
	body    string
	request *http.Request
}

func (r *httpRequest) Lookup(name string) (any, bool) {
	switch name {
	case "Body":
		return r.body, true
	case "Method":
		return r.request.Method, true
	case "Path":
		return r.request.URL.Path, true
	case "PathValue":
		return particle.HostFunc(func(args ...any) ([]any, error) {
			values := particle.Args(args)
			if err := values.Expect(1); err != nil {
				return nil, err
			}

			key, err := values.String(0)
			if err != nil {
				return nil, err
			}

			return []any{r.request.PathValue(key)}, nil
		}), true
	default:
		return nil, false
	}
}

type httpResponse struct {
	writer  http.ResponseWriter
	status  int
	written bool
}

func (r *httpResponse) writeError(status int, message string) {
	if r.written {
		return
	}

	data, err := json.Marshal(map[string]any{"error": message})
	if err != nil {
		http.Error(r.writer, message, status)
		r.written = true

		return
	}

	r.writer.Header().Set("Content-Type", "application/json")
	r.writer.WriteHeader(status)
	r.written = true

	if _, err = r.writer.Write(data); err != nil {
		log.Printf("write error response: %v", err)
	}
}

func (r *httpResponse) Lookup(name string) (any, bool) {
	switch name {
	case "Status":
		return int64(r.status), true
	case "Json":
		return particle.HostFunc(func(args ...any) ([]any, error) {
			values := particle.Args(args)
			if err := values.Expect(1); err != nil {
				return nil, err
			}

			value, err := values.Value(0)
			if err != nil {
				return nil, err
			}

			if r.written {
				return nil, fmt.Errorf("response already written")
			}

			data, err := json.Marshal(value)
			if err != nil {
				r.writeError(http.StatusInternalServerError, "cannot encode response")

				return nil, nil
			}

			r.writer.Header().Set("Content-Type", "application/json")
			r.writer.WriteHeader(r.status)
			r.written = true

			if _, err = r.writer.Write(data); err != nil {
				log.Printf("write response: %v", err)
			}

			return nil, nil
		}), true
	default:
		return nil, false
	}
}

func (r *httpResponse) Set(name string, value any) error {
	if name != "Status" {
		return fmt.Errorf("unknown member %q", name)
	}

	status, ok := value.(int64)
	if !ok {
		return fmt.Errorf("response status must be a number, got %T", value)
	}

	r.status = int(status)

	return nil
}

type routeHandler struct {
	callback particle.Callable
}

func (h *routeHandler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	body, err := io.ReadAll(request.Body)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)

		return
	}

	if err = request.Body.Close(); err != nil {
		log.Printf("close request body: %v", err)
	}

	response := &httpResponse{
		writer: writer,
		status: http.StatusOK,
	}

	callRequest := &httpRequest{
		body:    string(body),
		request: request,
	}

	if _, err = particle.CallWithContext(request.Context(), h.callback, callRequest, response); err != nil {
		log.Printf("callback error: %v", err)
		response.writeError(http.StatusInternalServerError, "internal server error")

		return
	}

	if !response.written {
		response.writeError(http.StatusInternalServerError, "empty response")
	}
}

type server struct {
	address    string
	stage      *http.ServeMux
	live       atomic.Pointer[http.ServeMux]
	httpServer *http.Server
	started    bool
}

func newServer(addr string) *server {
	srv := &server{address: addr}
	srv.live.Store(http.NewServeMux())

	return srv
}

func (s *server) route(method string, args []any) error {
	values := particle.Args(args)

	if err := values.Expect(2); err != nil {
		return err
	}

	path, err := values.String(0)
	if err != nil {
		return err
	}

	callback, err := values.Callable(1)
	if err != nil {
		return err
	}

	s.stage.Handle(method+" "+path, &routeHandler{callback: callback})

	return nil
}

func (s *server) run(srv *http.Server) {
	log.Printf("listening on http://%s", s.address)

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("serve %s: %v", s.address, err)
	}
}

func (s *server) Lookup(name string) (any, bool) {
	switch name {
	case "Post":
		return particle.HostFunc(func(args ...any) ([]any, error) {
			return nil, s.route(http.MethodPost, args)
		}), true
	case "Get":
		return particle.HostFunc(func(args ...any) ([]any, error) {
			return nil, s.route(http.MethodGet, args)
		}), true
	default:
		return nil, false
	}
}

func (s *server) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	s.live.Load().ServeHTTP(writer, request)
}

type HTTP struct {
	mtx   sync.RWMutex
	stage map[string]*server
	live  map[string]*server
}

func NewHTTP() *HTTP {
	return &HTTP{
		stage: make(map[string]*server),
		live:  make(map[string]*server),
	}
}

func (m *HTTP) server(addr string) *server {
	m.mtx.Lock()
	defer m.mtx.Unlock()

	srv, ok := m.live[addr]
	if !ok {
		srv = newServer(addr)
	}

	srv.stage = http.NewServeMux()
	m.stage[addr] = srv

	return srv
}

func (m *HTTP) compare() (added, removed []*server) {
	for addr, srv := range m.live {
		if _, ok := m.stage[addr]; !ok {
			removed = append(removed, srv)
		}
	}

	for _, srv := range m.stage {
		added = append(added, srv)
	}

	return added, removed
}

func (m *HTTP) Name() string {
	return "http"
}

func (m *HTTP) Lookup(name string) (any, bool) {
	switch name {
	case "Server":
		return particle.HostFunc(func(args ...any) ([]any, error) {
			values := particle.Args(args)
			if err := values.Expect(1); err != nil {
				return nil, err
			}

			config, err := values.Map(0)
			if err != nil {
				return nil, err
			}

			addr, ok := config["address"].(string)
			if !ok {
				return nil, particle.ArgumentErrorf("config \"address\" must be a string, got %T", config["address"])
			}

			return []any{m.server(addr)}, nil
		}), true
	case "OK":
		return int64(http.StatusOK), true
	case "NotFound":
		return int64(http.StatusNotFound), true
	case "InternalServerError":
		return int64(http.StatusInternalServerError), true
	default:
		return nil, false
	}
}

// Init applies the last configuration: stops removed servers, publishes routes
// and starts added servers.
func (m *HTTP) Init() error {
	m.mtx.Lock()
	defer m.mtx.Unlock()

	added, removed := m.compare()

	for _, srv := range removed {
		if err := srv.httpServer.Close(); err != nil {
			log.Printf("stop %s: %v", srv.address, err)
			continue
		}

		delete(m.live, srv.address)
	}

	for _, srv := range added {
		srv.live.Store(srv.stage)
		srv.stage = nil
		m.live[srv.address] = srv

		if srv.started {
			continue
		}

		srv.started = true

		srv.httpServer = &http.Server{
			Addr:              srv.address,
			Handler:           srv,
			ReadHeaderTimeout: 10 * time.Second,
		}

		go srv.run(srv.httpServer)
	}

	clear(m.stage)

	return nil
}
