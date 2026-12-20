package main

import "testing"

func TestLoopback(t *testing.T) {
	if err := probe(); err != nil {
		t.Fatal(err)
	}
}
