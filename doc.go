// Package particle implements the Particle configuration language.
//
// A Compiler parses one or more .ptc source files into a Program. The host
// registers native Modules before compilation, then runs Program.Configure or
// Program.ConfigureContext. Configuration executes the entry file and its
// imports, builds module state, and registers callbacks. After successful
// configuration, the compiled script and every language collection reachable
// from a captured callback environment are frozen; callback invocations use
// private frames and may run concurrently.
//
// Values crossing the module boundary are represented by Value, an alias for
// any. The supported representations are nil, bool, int64, float64, string,
// *Array, *Map, Callable, error, and opaque native objects. HostFunc converts
// Go integers and floats to numbers, slices to arrays, string-keyed maps to
// maps, and leaves other values as native objects.
//
// Module methods are host code. Particle does not recover panics: a panic in a
// module method is a bug in the embedding application. Use Args to check arity
// and argument types without panicking, and HostFuncContext when a method needs
// a context. CallWithContext propagates a context to a ContextCallable and is
// the recommended way for modules to invoke callbacks.
package particle
