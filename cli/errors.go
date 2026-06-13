package cli

import "errors"

// sentinel is a placeholder; extend as the library grows.
var errNotFound = errors.New("not found")

func isNotFound(err error) bool {
	return errors.Is(err, errNotFound)
}
