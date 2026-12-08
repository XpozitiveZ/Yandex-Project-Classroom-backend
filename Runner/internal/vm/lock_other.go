//go:build !linux

package vm

import "errors"

func WithHostLock(func() error) error {
	return errors.New("runner VM operations require Linux")
}
