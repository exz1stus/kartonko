package image

import "fmt"

// async runs f next to the caller, and returns a function that waits for the
// result. Reading a broken file can panic, which would end the server here.
func async[T any](f func() (T, error)) (wait func() (T, error)) {
	type result struct {
		value T
		err   error
	}
	done := make(chan result, 1) // Nobody may wait for it.
	go func() {
		var r result
		defer func() {
			if cause := recover(); cause != nil {
				r.err = fmt.Errorf("panic: %v", cause)
			}
			done <- r
		}()
		r.value, r.err = f()
	}()
	return func() (T, error) {
		r := <-done
		return r.value, r.err
	}
}
