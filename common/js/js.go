package js

import (
	"context"
	"errors"

	"github.com/grafana/sobek"
)

// Unmarshal runs code and unmarshals the JSON value of expr into v.
func Unmarshal[T ~string | ~[]byte](code T, expr string, v any, opts ...Option) error {
	if len(code) == 0 {
		return errors.New("js: empty code")
	}

	o := options{
		timeout: defaultTimeout,
		vars:    map[string]any{},
	}
	for _, opt := range opts {
		opt(&o)
	}

	ctx, cancel := context.WithTimeout(context.Background(), o.timeout)
	defer cancel()

	r := NewRuntime()
	for name, val := range o.vars {
		if err := r.Set(ctx, name, val); err != nil {
			return err
		}
	}
	runErr := r.Run(ctx, string(code))
	if _, ok := errors.AsType[*sobek.InterruptedError](runErr); ok {
		return runErr
	}
	// expr may still be defined after a script error.
	if err := r.Unmarshal(ctx, expr, v); err != nil {
		return errors.Join(err, runErr)
	}
	return nil
}

// UnmarshalObject decodes a named global or, for an empty name, the script result.
//
// Deprecated: Use Unmarshal for trusted expressions.
func UnmarshalObject[T ~string | ~[]byte](code T, name string, v any) error {
	if len(code) == 0 {
		return errors.New("empty JS code snippet")
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()
	r := NewRuntime()
	if name == "" {
		return r.Unmarshal(ctx, string(code), v)
	}
	runErr := r.Run(ctx, string(code))
	if _, ok := errors.AsType[*sobek.InterruptedError](runErr); ok {
		return runErr
	}
	return r.do(ctx, func() error {
		// The legacy API takes a literal name, never executable code.
		val := r.vm.Get(name)
		if val == nil {
			return errors.Join(errors.New("js: global not found"), runErr)
		}
		return unmarshalValue(val, v)
	})
}
