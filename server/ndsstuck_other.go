//go:build !linux

package main

func ndsQueueStuck(bool) bool { return false }
