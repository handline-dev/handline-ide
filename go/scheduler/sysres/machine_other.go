//go:build !darwin && !linux

package sysres

import (
	"context"
	"errors"
)

func thisMachine(_ context.Context) (Machine, error) {
	return Machine{}, errors.New("RAM and load are read on macOS and Linux only")
}
