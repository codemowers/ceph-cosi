package main

import (
	"context"
	"testing"
)

func TestInvalidModeFailsBeforeBackendInitialization(t *testing.T) {
	old := *mode
	defer func() { *mode = old }()
	*mode = "invalid"
	if err := run(context.Background()); err == nil {
		t.Fatal("invalid mode accepted")
	}
}
func TestRejectNetworkSocket(t *testing.T) {
	if l, err := listen("tcp://127.0.0.1:0"); err == nil {
		l.Close()
		t.Fatal("network socket accepted")
	}
}
