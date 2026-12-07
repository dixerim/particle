// Package particle implements the Particle configuration language.
//
// # Embedding
//
// A Compiler parses one or more .ptc source files into a Program. The host
// registers native Modules before compilation, then runs Program.Configure or
// Program.ConfigureContext. Configuration executes the entry file and its
// imports, builds module state, and registers callbacks. After successful
// configuration, the compiled script and every language collection reachable
// from a captured callback environment are frozen.
//
// A minimal host looks like this:
//
//	compiler := particle.NewCompiler()
//	if err := compiler.RegisterModule(logModule); err != nil {
//		// handle error
//	}
//
//	program, err := compiler.Compile(os.DirFS("config"), "main.ptc")
//	if err != nil {
//		// handle error
//	}
//
//	if err = program.Configure(); err != nil {
//		// handle error
//	}
//
// Configuration may run once per Program. Use ConfigureContext to cancel it
// between statements and loop iterations.
//
// # Values
//
// Values crossing the module boundary are represented by Value, an alias for
// any. The supported representations are nil, bool, int64, float64, string,
// *Array, *Map, Callable, error, and opaque native objects. HostFunc converts
// Go integers and floats to numbers, slices to arrays, string-keyed maps to
// maps, and leaves other values as native objects. Arrays and maps are copied
// across the HostFunc boundary; native objects are passed by reference.
// Modules that need raw Particle values can implement Callable directly and
// take responsibility for the lifetime of retained values.
//
// # Modules
//
// Module methods are host code. Particle does not recover panics: a panic in a
// module method is a bug in the embedding application. Use Args to check arity
// and argument types without panicking. Argument errors abort evaluation;
// other errors returned from HostFunc become Particle error values.
//
// # Callbacks and concurrency
//
// Callbacks are created during configuration and may be invoked concurrently.
// Each invocation gets a private frame. Captured language collections are
// frozen; native objects are not. Collections created inside a callback remain
// mutable and belong to that invocation. ContextCallable and HostFuncContext
// let module methods observe cancellation; CallWithContext is the recommended
// way for a module to invoke a callback.
//
// # Diagnostics
//
// Compile-time and runtime errors carry file:line:column positions when one is
// available, and wrapped host errors remain discoverable through errors.Is and
// errors.AsType. The exact wording of diagnostic messages is not part of the
// compatibility contract.
//
// # Compatibility
//
// The exported API and the documented language semantics follow semantic
// versioning. See COMPATIBILITY.md in the repository for the covered surface,
// unsupported cases, and supported Go versions.
package particle
