//go:build linux && !(amd64 || arm64)

package eklentiajan

// kafesSeccomp bu mimaride kurulmaz (süzgeç amd64/arm64 numaralarıyla yazıldı).
func kafesSeccomp() error { return nil }
