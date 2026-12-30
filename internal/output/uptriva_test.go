package output

import (
	"testing"

	"github.com/uptriva/vmware-connector/internal/config"
)

func TestRejectsPlaintextRemoteEndpoint(t *testing.T) {
	_, err := NewUptrivaOutput(config.UptrivaOutput{Endpoint: "http://api.uptriva.com"})
	if err == nil {
		t.Fatal("plaintext http to remote host must be rejected")
	}
}

func TestAcceptsLocalhostHttp(t *testing.T) {
	if _, err := NewUptrivaOutput(config.UptrivaOutput{Endpoint: "http://localhost:3000"}); err != nil {
		t.Fatalf("localhost http should be accepted: %v", err)
	}
	if _, err := NewUptrivaOutput(config.UptrivaOutput{Endpoint: "http://127.0.0.1:3000"}); err != nil {
		t.Fatalf("127.0.0.1 http should be accepted: %v", err)
	}
}

func TestAcceptsHttps(t *testing.T) {
	if _, err := NewUptrivaOutput(config.UptrivaOutput{Endpoint: "https://api.uptriva.com"}); err != nil {
		t.Fatalf("https should be accepted: %v", err)
	}
}

func TestRejectsGarbage(t *testing.T) {
	if _, err := NewUptrivaOutput(config.UptrivaOutput{Endpoint: "not-a-url"}); err == nil {
		t.Fatal("garbage endpoint must be rejected")
	}
}
