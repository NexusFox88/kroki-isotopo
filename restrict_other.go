//go:build !linux

package main

// Native development only. The deployment image always targets Linux.
func restrictWorker() error { return nil }
