package main

import "testing"

func TestNewClient(t *testing.T) {
	if NewClient("fake-api-key") == nil {
		t.Fatal("NewClient returned nil")
	}
}

func TestNewClientWithURL(t *testing.T) {
	if NewClientWithURL("fake-api-key", "http://localhost:8080/graphql") == nil {
		t.Fatal("NewClientWithURL returned nil")
	}
}
