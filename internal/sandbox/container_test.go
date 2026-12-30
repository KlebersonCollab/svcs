package sandbox_test

import (
	"slices"
	"testing"

	"github.com/kleber/svcs/internal/sandbox"
)

func TestBuildContainerExec(t *testing.T) {
	bin, args, err := sandbox.BuildContainerExec("docker", "golang:1.26", "/tmp/ws-123", "go", []string{"test", "./..."})
	if err != nil {
		t.Fatalf("BuildContainerExec error = %v", err)
	}
	if bin != "docker" {
		t.Fatalf("expected docker binary, got %q", bin)
	}
	wantPrefix := []string{"run", "--rm", "--network=none", "-v", "/tmp/ws-123:/workspace", "-w", "/workspace", "golang:1.26", "go", "test", "./..."}
	if !slices.Equal(args, wantPrefix) {
		t.Fatalf("unexpected container args:\ngot:  %v\nwant: %v", args, wantPrefix)
	}

	if _, _, err := sandbox.BuildContainerExec("invalid-runtime", "", "/tmp/ws", "go", nil); err == nil {
		t.Fatalf("expected error for invalid container runtime")
	}
}
