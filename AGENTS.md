0. Before writing, refactoring, or reviewing any code, it is strictly required to first check the exact language and
   toolchain version declared by the project (the `go` directive in `go.mod` for Go, or the equivalent for another
   language), and then carefully research which capabilities that specific version actually has. Decisions and
   statements about what the language can or cannot express must be based on the documentation, release notes, or
   specification of that version, not on memory of older versions. If a feature is suspected to be unavailable, verify
   it against the installed toolchain (for example with a throwaway compile) before ruling out a design. Do not claim
   that something is impossible without such a check.

1. It is forbidden to create unnecessary functions and methods. If a method is used only once, it is not needed. Example
   of what not to do:

```
type ResponsePool struct {
	bytesPool *bytesPool
	respPool  *sync.Pool
}

func newResponse() *Response {
	return &Response{
		Headers: make(map[string]string),
		Cookies: make(map[string]string),
	}
}

func NewResponsePool(size int) *ResponsePool {
	return &ResponsePool{
		bytesPool: newBytesPool(size),
		respPool: &sync.Pool{
			New: func() any {
				return newResponse()
			},
		},
	}
}
```

The `newResponse` function is unnecessary, not directly involved in the work, and not reused.

2. It is forbidden to detach functions from their context. A package must not contain private functions that do not
   belong to a specific context.

Example of what not to do:

```
func parseAddress() (*net.Addr, error) {
    ...
}

type Client struct{

}

func (c *Client) Run() error {
    addr, err := parseAddress()
    ...
}
```

Example of how it should be done:

```
type Client struct{

}

func (c *Client) parseAddress() (*net.Addr, error) {
    ...
}

func (c *Client) Run() error {
    addr, err := c.parseAddress()
    ...
}
```

3. Methods and functions in a package must be defined in the order they are used. First comes the struct constructor or
   package `init`, then private struct or package methods, then public ones. It is not allowed to have a situation where
   a method is called first and defined later below.
4. When developing low-level components such as repositories, services, queues, caches, and similar pieces, it is
   forbidden to validate user input. Example of what not to do:

```
func (p *ResponsePool) Put(resp *Response) {
	if resp == nil {
		return
	}

	p.bytesPool.Put(resp.Body)

	resp.StatusCode = 0
	clear(resp.Headers)
	clear(resp.Cookies)
	resp.Body = nil

	p.respPool.Put(resp)
}
```

The `if resp == nil` check is unnecessary. Base components must panic the same way the Go runtime does when they are
used incorrectly.

5. It is forbidden to invent usage context. Example:

```
func (p *bytesPool) Put(b []byte) {
	if cap(b) < p.size {
		return
	}

	p.pool.Put(b[:0])
}
```

The `cap(b) < p.size` check is unnecessary because `bytesPool` is a private structure and its usage context is fully
known inside the package. You must ask the question: "Who can put a `[]byte` into the pool that satisfies the condition
`cap(b) < p.size`?". For private structures, the answer is obviously: no one. Also consider rule 4: if you are
developing a core application component not directly related to data structures filled by the user, nothing should be
validated.

6. If the topic is graceful shutdown or lifecycle-related mechanics, component initialization must be checked. Example:

```
type Storage struct {
    orm *gorm.DB
}

func (s *Storage) Connect() error {
    orm, err := lib.CreateORM()
    if err != nil {
        return err
    }

    s.orm = orm

    return nil
}

func (s *Storage) Close() {
    if s.orm != nil {
        if err := s.orm.Close(); err != nil {
            log.Error(err)
        }
    }
}

```

In this example, the `s.orm != nil` check is required because the object's lifecycle allows `s.orm` to still be
uninitialized at the moment `Close()` is called.

7. Rule 6 shows how to deal with closing various `io.Reader`, `io.ReadCloser`, `io.WriteCloser`, and similar objects
   that return an `error`. It is forbidden to ignore such errors using a construct like `_ = reader.Close()`. The error
   must be written to the log. If the project's logging system is not initialized, the standard Go `log` package may be
   used.
8. Anonymous routines are forbidden. Routine code must be moved into separate methods, strictly following rule 1.
   Example of what not to do:

```
type Client struct {
   cli *http.Client
}

func (c *Client) Run(ctx context.Context) error {
   go func() {
      ...
      cli.Do()
      ...
   }()
}
```

Example of how it should be done:

```
type Client struct {
   cli *http.Client
}

func (c *Client) poll(ctx context.Context) {
    ...
    cli.Do(...)
    ...
}

func (c *Client) Run(ctx context.Context) error {
   ...
   go c.poll()
   ...
}
```

9. Anonymous defers are forbidden. Deferred code must be moved into separate methods, strictly following rule 1. Example
   of what not to do:

```
type Client struct {
   cli *http.Client
}

func (c *Client) Run(ctx context.Context) error {
   go func() {
      ...
      cli.Do()
      ...
   }()

   defer func() {
      ...
      cli.Close()
      ...
   }()
}
```

Example of how it should be done:

```
type Client struct {
   cli *http.Client
}

func (c *Client) poll(ctx context.Context) {
    ...
    cli.Do(...)
    ...
}

func (c *Client) close() {
   if err := c.cli.Close(); err != nil {
      log.Error(err)
   }
}

func (c *Client) Run(ctx context.Context) error {
   ...
   go c.poll()
   defer c.close()
   ...
}
```

10. Re-allocation of errors is forbidden. Example of what not to do:

```
err := user.Delete(userID)
if err != nil {
   return err
}

err := accounts.Delete(userID)
if err != nil {
   return err
}
```

Example of how it should be done:

```
err := user.Delete(userID)
if err != nil {
   return err
}

err = accounts.Delete(userID)
if err != nil {
   return err
}
```

11. It is forbidden to use `errors.Join()` for two errors. Example of what not to do:

```
bus, err := godbus.NewConn(raw, godbus.WithContext(ctx))

if err != nil {
	closeErr := raw.Close()

	if closeErr != nil {
		return nil, errors.Join(err, closeErr)
	}

	return nil, err
}
```

Example of how it should be done:

```
err = bus.Auth([]godbus.Auth{godbus.AuthExternal(strconv.Itoa(os.Getuid()))})
if err != nil {
	if closeErr := bus.Close(); closeErr != nil {
		return nil, fmt.Errorf("close connection error: %w while handling: %w", closeErr, err)
	}

	return nil, err
}
```

If more than two errors need to be combined, using `errors.Join()` is allowed.