//go:build !linux

package eklentiajan

import (
	"errors"
	"io"
	"os/exec"
	"time"
)

func selinuxEnforcing() bool { return false }

func socketStdio(*exec.Cmd, []byte, io.Writer, io.Writer) (func(), func(time.Duration), error) {
	return nil, nil, errors.ErrUnsupported
}
