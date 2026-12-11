//go:build !linux

package eklentiajan

import (
	"context"
	"errors"
)

// KafesArg bkz. kafes_linux.go.
const KafesArg = "__bekci-kafes"

// Kafes yalnız Linux'ta.
type Kafes struct{ Exe string }

// KafesHazir Linux dışında hep false.
func KafesHazir() (bool, string) { return false, "yalnız Linux" }

// NewKafes Linux dışında nil.
func NewKafes() *Kafes { return nil }

// Run Linux dışında çalışmaz.
func (k *Kafes) Run(ctx context.Context, s Spec) Outcome {
	return Outcome{ExitCode: -1, Err: errors.New("kafes yalnız Linux")}
}

// KafesGiris Linux dışında hata.
func KafesGiris(args []string) int { return 125 }
