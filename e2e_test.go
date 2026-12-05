package particle

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
)

const (
	e2eHTTPPost                = int64(1)
	e2eHTTPBadRequest          = int64(400)
	e2eHTTPInternalServerError = int64(500)
	e2eHTTPAccepted            = int64(202)

	e2eSMPPClientConnected    = int64(1)
	e2eSMPPClientDisconnected = int64(2)
	e2eSMPPDeliverSM          = int64(3)
)

type e2eLogEntry struct {
	level string
	args  []any
}

type e2eLog struct {
	mu      sync.Mutex
	entries []e2eLogEntry
}

func (l *e2eLog) Name() string {
	return "log"
}

func (l *e2eLog) Lookup(name string) (any, bool) {
	switch name {
	case "Info":
		return HostFunc(func(args ...any) ([]any, error) {
			l.record("info", args)

			return nil, nil
		}), true
	case "Error":
		return HostFunc(func(args ...any) ([]any, error) {
			l.record("error", args)

			return nil, nil
		}), true
	default:
		return nil, false
	}
}

func (l *e2eLog) record(level string, args []any) {
	l.mu.Lock()
	l.entries = append(l.entries, e2eLogEntry{level: level, args: args})
	l.mu.Unlock()
}

func (l *e2eLog) snapshot() []e2eLogEntry {
	l.mu.Lock()
	defer l.mu.Unlock()

	return slices.Clone(l.entries)
}

type e2eQuery struct {
	statement string
	args      any
}

type e2eDB struct {
	mu      sync.Mutex
	pings   int
	execs   []string
	queries []e2eQuery
	rows    []map[string]any
}

func (d *e2eDB) Lookup(name string) (any, bool) {
	switch name {
	case "Ping":
		return HostFunc(func(args ...any) ([]any, error) {
			d.mu.Lock()
			d.pings++
			d.mu.Unlock()

			return []any{nil}, nil
		}), true
	case "Exec":
		return HostFunc(func(args ...any) ([]any, error) {
			statement, _ := args[0].(string)

			d.mu.Lock()
			d.execs = append(d.execs, statement)
			d.mu.Unlock()

			return []any{nil}, nil
		}), true
	case "Query":
		return HostFunc(func(args ...any) ([]any, error) {
			statement, _ := args[0].(string)

			var queryArgs any
			if len(args) > 1 {
				queryArgs = args[1]
			}

			d.mu.Lock()
			d.queries = append(d.queries, e2eQuery{statement: statement, args: queryArgs})
			rows := slices.Clone(d.rows)
			d.mu.Unlock()

			return []any{rows, nil}, nil
		}), true
	default:
		return nil, false
	}
}

func (d *e2eDB) snapshot() (int, []string, []e2eQuery) {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.pings, slices.Clone(d.execs), slices.Clone(d.queries)
}

type e2eDBModule struct {
	name string
	db   *e2eDB
}

func (m *e2eDBModule) Name() string {
	return m.name
}

func (m *e2eDBModule) Lookup(name string) (any, bool) {
	if name != "Connect" {
		return nil, false
	}

	return HostFunc(func(args ...any) ([]any, error) {
		return []any{m.db, nil}, nil
	}), true
}

type e2eStrings struct{}

func (e2eStrings) Name() string {
	return "strings"
}

func (e2eStrings) Lookup(name string) (any, bool) {
	switch name {
	case "TrimSpace":
		return HostFunc(func(args ...any) ([]any, error) {
			value, _ := args[0].(string)

			return []any{strings.TrimSpace(value)}, nil
		}), true
	case "Printf":
		return HostFunc(func(args ...any) ([]any, error) {
			format, _ := args[0].(string)
			values, _ := args[1].([]any)

			return []any{fmt.Sprintf(format, values...)}, nil
		}), true
	default:
		return nil, false
	}
}

type e2eJSON struct{}

func (e2eJSON) Name() string {
	return "json"
}

func (e2eJSON) Lookup(name string) (any, bool) {
	if name != "Decode" {
		return nil, false
	}

	return HostFunc(func(args ...any) ([]any, error) {
		switch value := args[0].(type) {
		case map[string]any:
			return []any{value, nil}, nil
		case string:
			var decoded map[string]any
			if err := json.Unmarshal([]byte(value), &decoded); err != nil {
				return []any{nil, err}, nil
			}

			return []any{decoded, nil}, nil
		default:
			return []any{nil, fmt.Errorf("cannot decode %T", value)}, nil
		}
	}), true
}

type e2eHTTP struct {
	server   *e2eHTTPServer
	operator map[string]any
}

func newE2EHTTP() *e2eHTTP {
	return &e2eHTTP{
		server: &e2eHTTPServer{
			handlers: make(map[any]Callable),
		},
		operator: map[string]any{
			"Name": "OperatorName",
		},
	}
}

func (h *e2eHTTP) Name() string {
	return "http"
}

func (h *e2eHTTP) Lookup(name string) (any, bool) {
	switch name {
	case "POST":
		return e2eHTTPPost, true
	case "BadRequest":
		return e2eHTTPBadRequest, true
	case "InternalServerError":
		return e2eHTTPInternalServerError, true
	case "Accepted":
		return e2eHTTPAccepted, true
	case "Listen":
		return HostFunc(func(args ...any) ([]any, error) {
			return []any{h.server}, nil
		}), true
	case "GET":
		return HostFunc(func(args ...any) ([]any, error) {
			return []any{&e2eHTTPGetResponse{Body: h.operator}, nil}, nil
		}), true
	default:
		return nil, false
	}
}

type e2eHTTPServer struct {
	mu       sync.Mutex
	handlers map[any]Callable
}

func (s *e2eHTTPServer) Lookup(name string) (any, bool) {
	if name != "On" {
		return nil, false
	}

	return HostFunc(func(args ...any) ([]any, error) {
		callback, ok := args[1].(Callable)
		if !ok {
			return nil, fmt.Errorf("callback expected, got %T", args[1])
		}

		s.mu.Lock()
		s.handlers[args[0]] = callback
		s.mu.Unlock()

		return nil, nil
	}), true
}

func (s *e2eHTTPServer) handler(event any) Callable {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.handlers[event]
}

type e2eHTTPRequest struct {
	Body any
}

func (r *e2eHTTPRequest) Lookup(name string) (any, bool) {
	if name != "Body" {
		return nil, false
	}

	return r.Body, true
}

type e2eHTTPGetResponse struct {
	Body any
}

func (r *e2eHTTPGetResponse) Lookup(name string) (any, bool) {
	if name != "Body" {
		return nil, false
	}

	return r.Body, true
}

type e2eHTTPResponse struct {
	mu     sync.Mutex
	status any
	body   any
	json   any
}

func (r *e2eHTTPResponse) Lookup(name string) (any, bool) {
	switch name {
	case "Status":
		r.mu.Lock()
		value := r.status
		r.mu.Unlock()

		return value, true
	case "Body":
		r.mu.Lock()
		value := r.body
		r.mu.Unlock()

		return value, true
	case "Json":
		return HostFunc(func(args ...any) ([]any, error) {
			r.mu.Lock()
			r.json = args[0]
			r.mu.Unlock()

			return nil, nil
		}), true
	default:
		return nil, false
	}
}

func (r *e2eHTTPResponse) Set(name string, value any) error {
	switch name {
	case "Status":
		r.mu.Lock()
		r.status = value
		r.mu.Unlock()

		return nil
	case "Body":
		r.mu.Lock()
		r.body = value
		r.mu.Unlock()

		return nil
	default:
		return fmt.Errorf("unknown member %q", name)
	}
}

func (r *e2eHTTPResponse) statusValue() any {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.status
}

func (r *e2eHTTPResponse) jsonValue() any {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.json
}

type e2eSMPP struct {
	mu      sync.Mutex
	clients []*e2eSMPPClient
}

func (m *e2eSMPP) Name() string {
	return "smpp"
}

func (m *e2eSMPP) Lookup(name string) (any, bool) {
	switch name {
	case "Client":
		return HostFunc(func(args ...any) ([]any, error) {
			config, ok := args[0].(map[string]any)
			if !ok {
				return nil, fmt.Errorf("config expected, got %T", args[0])
			}

			client := &e2eSMPPClient{
				config: config,
				events: make(map[any]Callable),
				pdus:   make(map[any]Callable),
			}

			m.mu.Lock()
			m.clients = append(m.clients, client)
			m.mu.Unlock()

			return []any{client}, nil
		}), true
	case "ClientConnected":
		return e2eSMPPClientConnected, true
	case "ClientDisconnected":
		return e2eSMPPClientDisconnected, true
	case "DeliverSM":
		return e2eSMPPDeliverSM, true
	case "SplitMessage":
		return HostFunc(func(args ...any) ([]any, error) {
			return []any{[]map[string]any{
				{"part": int64(1)},
				{"part": int64(2)},
			}}, nil
		}), true
	default:
		return nil, false
	}
}

func (m *e2eSMPP) clientList() []*e2eSMPPClient {
	m.mu.Lock()
	defer m.mu.Unlock()

	return slices.Clone(m.clients)
}

type e2eSMPPClient struct {
	mu        sync.Mutex
	config    map[string]any
	events    map[any]Callable
	pdus      map[any]Callable
	started   bool
	submitted []any
}

func (c *e2eSMPPClient) Lookup(name string) (any, bool) {
	switch name {
	case "OnEvent":
		return HostFunc(func(args ...any) ([]any, error) {
			callback, ok := args[1].(Callable)
			if !ok {
				return nil, fmt.Errorf("callback expected, got %T", args[1])
			}

			c.mu.Lock()
			c.events[args[0]] = callback
			c.mu.Unlock()

			return nil, nil
		}), true
	case "OnPDU":
		return HostFunc(func(args ...any) ([]any, error) {
			callback, ok := args[1].(Callable)
			if !ok {
				return nil, fmt.Errorf("callback expected, got %T", args[1])
			}

			c.mu.Lock()
			c.pdus[args[0]] = callback
			c.mu.Unlock()

			return nil, nil
		}), true
	case "Start":
		return HostFunc(func(args ...any) ([]any, error) {
			c.mu.Lock()
			c.started = true
			c.mu.Unlock()

			return nil, nil
		}), true
	case "SubmitSM":
		return HostFunc(func(args ...any) ([]any, error) {
			c.mu.Lock()
			c.submitted = append(c.submitted, args[0])
			c.mu.Unlock()

			return []any{nil}, nil
		}), true
	default:
		return nil, false
	}
}

func (c *e2eSMPPClient) event(event any) Callable {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.events[event]
}

func (c *e2eSMPPClient) pdu(event any) Callable {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.pdus[event]
}

func (c *e2eSMPPClient) isStarted() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.started
}

func (c *e2eSMPPClient) submissions() []any {
	c.mu.Lock()
	defer c.mu.Unlock()

	return slices.Clone(c.submitted)
}

func (c *e2eSMPPClient) configValue(name string) any {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.config[name]
}

type e2eSMPPSource struct {
	GatewayName string
}

func (s *e2eSMPPSource) Lookup(name string) (any, bool) {
	if name != "GatewayName" {
		return nil, false
	}

	return s.GatewayName, true
}

type e2eSMPPPDUBody struct {
	SourceAddr      string
	DestinationAddr string
}

func (b *e2eSMPPPDUBody) Lookup(name string) (any, bool) {
	switch name {
	case "SourceAddr":
		return b.SourceAddr, true
	case "DestinationAddr":
		return b.DestinationAddr, true
	default:
		return nil, false
	}
}

type e2eSMPPPDU struct {
	Body *e2eSMPPPDUBody
}

func (p *e2eSMPPPDU) Lookup(name string) (any, bool) {
	if name != "Body" {
		return nil, false
	}

	return p.Body, true
}

type e2eHost struct {
	log      *e2eLog
	http     *e2eHTTP
	smpp     *e2eSMPP
	strings  *e2eStrings
	json     *e2eJSON
	mysql    *e2eDBModule
	postgres *e2eDBModule
}

func newE2EHost() *e2eHost {
	return &e2eHost{
		log:     &e2eLog{},
		http:    newE2EHTTP(),
		smpp:    &e2eSMPP{},
		strings: &e2eStrings{},
		json:    &e2eJSON{},
		mysql: &e2eDBModule{
			name: "mysql",
			db: &e2eDB{
				rows: []map[string]any{
					{
						"gateway_name":        "OperatorName",
						"address":             "127.0.0.1:2775",
						"system_id":           "system",
						"password":            "secret",
						"enquire_link_period": int64(1000),
						"reconnect_timeout":   int64(2000),
					},
				},
			},
		},
		postgres: &e2eDBModule{
			name: "postgres",
			db:   &e2eDB{},
		},
	}
}

func (h *e2eHost) modules() []Module {
	return []Module{h.log, h.http, h.smpp, h.strings, h.json, h.mysql, h.postgres}
}

func TestE2EScript(t *testing.T) {
	host := newE2EHost()

	compiler := NewCompiler()
	if err := compiler.RegisterModules(host.modules()...); err != nil {
		t.Fatal(err)
	}

	program, err := compiler.Compile(os.DirFS("testdata/e2e"), "main.ptc")
	if err != nil {
		t.Fatal(err)
	}

	if err = program.Configure(); err != nil {
		t.Fatal(err)
	}

	mysqlPings, mysqlExecs, mysqlQueries := host.mysql.db.snapshot()
	if mysqlPings != 1 {
		t.Fatalf("expected mysql ping, got %d", mysqlPings)
	}

	if !slices.Equal(mysqlExecs, []string{"DROP TABLE temp;"}) {
		t.Fatalf("unexpected mysql exec: %#v", mysqlExecs)
	}

	if len(mysqlQueries) != 1 || mysqlQueries[0].statement != "SELECT * FROM gateways WHERE protocol = ? AND status = ?" {
		t.Fatalf("unexpected mysql query: %#v", mysqlQueries)
	}

	postgresPings, _, _ := host.postgres.db.snapshot()
	if postgresPings != 1 {
		t.Fatalf("expected postgres ping, got %d", postgresPings)
	}

	for _, entry := range host.log.snapshot() {
		if entry.level == "error" {
			t.Fatalf("unexpected log error: %#v", entry.args)
		}
	}

	clients := host.smpp.clientList()
	if len(clients) != 1 {
		t.Fatalf("expected one SMPP client, got %d", len(clients))
	}

	client := clients[0]
	if !client.isStarted() {
		t.Fatal("expected SMPP client to start")
	}

	if value := client.configValue("name"); value != "OperatorName" {
		t.Fatalf("unexpected SMPP client name: %#v", value)
	}

	httpHandler := host.http.server.handler(e2eHTTPPost)
	if httpHandler == nil {
		t.Fatal("expected HTTP POST handler")
	}

	httpClosure, ok := httpHandler.(*Closure)
	if !ok {
		t.Fatalf("expected closure handler, got %T", httpHandler)
	}

	gateways, ok := httpClosure.captured["smppGateways"].(*Map)
	if !ok || !gateways.Frozen() {
		t.Fatalf("expected frozen smppGateways capture, got %#v", httpClosure.captured["smppGateways"])
	}

	request := &e2eHTTPRequest{
		Body: map[string]any{
			"Operator": "OperatorName",
			"text":     "hello",
		},
	}
	response := &e2eHTTPResponse{}

	if _, err = httpHandler.Call(request, response); err != nil {
		t.Fatal(err)
	}

	if status := response.statusValue(); status != e2eHTTPAccepted {
		t.Fatalf("expected HTTP status %d, got %#v", e2eHTTPAccepted, status)
	}

	body, ok := response.jsonValue().(map[string]any)
	if !ok {
		t.Fatalf("expected JSON body, got %#v", response.jsonValue())
	}

	if body["status"] != true || body["message"] != "message sent to OperatorName" {
		t.Fatalf("unexpected HTTP response: %#v", body)
	}

	if submissions := client.submissions(); len(submissions) != 2 {
		t.Fatalf("expected two submitted parts, got %#v", submissions)
	}

	pduHandler := client.pdu(e2eSMPPDeliverSM)
	if pduHandler == nil {
		t.Fatal("expected SMPP PDU handler")
	}

	source := &e2eSMPPSource{GatewayName: "OperatorName"}
	pdu := &e2eSMPPPDU{
		Body: &e2eSMPPPDUBody{
			SourceAddr:      " 123456 ",
			DestinationAddr: " 654321 ",
		},
	}

	if _, err = pduHandler.Call(source, pdu); err != nil {
		t.Fatal(err)
	}

	_, _, postgresQueries := host.postgres.db.snapshot()
	if len(postgresQueries) != 1 {
		t.Fatalf("expected one postgres query, got %#v", postgresQueries)
	}

	query := postgresQueries[0]
	if query.statement != "INSERT INTO deliveries VALUES(:source_addr, :destination_addr)" {
		t.Fatalf("unexpected postgres query: %#v", query)
	}

	queryArgs, ok := query.args.(map[string]any)
	if !ok {
		t.Fatalf("expected postgres query args, got %#v", query.args)
	}

	if queryArgs[":source_addr"] != "123456" || queryArgs[":destination_addr"] != "654321" {
		t.Fatalf("unexpected trimmed query args: %#v", queryArgs)
	}
}
