package particle

import (
	"errors"
	"fmt"

	"github.com/alecthomas/participle/v2/lexer"
)

type diagnosticError struct {
	pos lexer.Position
	err error
}

func (e *diagnosticError) Error() string {
	return fmt.Sprintf("%s: %v", e.pos, e.err)
}

func (e *diagnosticError) Unwrap() error {
	return e.err
}

func diagnose(pos lexer.Position, err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, errBreak) || errors.Is(err, errContinue) {
		return err
	}

	if _, ok := errors.AsType[returnSignal](err); ok {
		return err
	}

	if _, ok := errors.AsType[*diagnosticError](err); ok {
		return err
	}

	return &diagnosticError{pos: pos, err: err}
}
