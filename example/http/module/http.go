package module

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"

	"github.com/octetworks/particle"
)

func NewHTTP() *HTTP {
	return &HTTP{}
}

type HTTP struct {
	server *Server
}

func (m *HTTP) Name() string {
	return "http"
}

func (m *HTTP) Lookup(name string) (any, bool) {
	switch name {
	case "Server":
		return particle.HostFunc(func(args ...any) ([]any, error) {
			config, _ := args[0].(map[string]any)
			address, _ := config["address"].(string)

			server := &Server{
				address: address,
				mux:     http.NewServeMux(),
			}

			m.server = server

			return []any{server}, nil
		}), true
	case "BadRequest":
		return int64(http.StatusBadRequest), true
	case "Created":
		return int64(http.StatusCreated), true
	case "NotFound":
		return int64(http.StatusNotFound), true
	case "InternalServerError":
		return int64(http.StatusInternalServerError), true
	default:
		return nil, false
	}
}

func (m *HTTP) Server() *Server {
	return m.server
}

type Server struct {
	address string
	mux     *http.ServeMux
}

func (s *Server) Address() string {
	return s.address
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) Lookup(name string) (any, bool) {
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

func (s *Server) route(method string, args []any) error {
	path, ok := args[0].(string)
	if !ok {
		return fmt.Errorf("route path must be a string, got %T", args[0])
	}

	callback, ok := args[1].(particle.Callable)
	if !ok {
		return fmt.Errorf("route callback expected, got %T", args[1])
	}

	s.mux.Handle(method+" "+path, &routeHandler{callback: callback})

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

	if _, err = h.callback.Call(callRequest, response); err != nil {
		log.Printf("callback error: %v", err)
		response.writeError(http.StatusInternalServerError, "internal server error")

		return
	}

	if !response.written {
		response.writeError(http.StatusInternalServerError, "empty response")
	}
}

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
			key, _ := args[0].(string)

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

func (r *httpResponse) Lookup(name string) (any, bool) {
	switch name {
	case "Status":
		return int64(r.status), true
	case "Json":
		return particle.HostFunc(func(args ...any) ([]any, error) {
			if r.written {
				return nil, fmt.Errorf("response already written")
			}

			data, err := json.Marshal(args[0])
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
