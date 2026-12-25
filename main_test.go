package main

import (
	"context"
	"io"
	"net"
	"strconv"
	"testing"
)

func TestParse(t *testing.T) {
	o, err := parse([]string{"-port", "4000", "-check"}, io.Discard)
	if err != nil || o.chatPort != 4000 || !o.check || o.model == "" {
		t.Fatalf("%+v %v", o, err)
	}
	for _, bad := range [][]string{{"up"}, {"-nope"}} {
		if _, err := parse(bad, io.Discard); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}

func TestRunRefusesABusyPort(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	n, _ := strconv.Atoi(port)
	if run(context.Background(), options{gatewayPort: n, dir: t.TempDir()}) == nil {
		t.Fatal("started on a busy port")
	}
}
