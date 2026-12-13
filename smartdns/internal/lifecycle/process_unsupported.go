//go:build !linux

package lifecycle

func newProcessBackend(ProcessOptions) (processBackend, error) {
	return nil, ErrProcessUnavailable
}
