package sandbox

import (
	"errors"
	"fmt"
	"strings"
)

var ErrInvalidSandboxRuntime = errors.New("invalid sandbox runtime")

const defaultContainerImage = "golang:1.26-bookworm"

// BuildContainerExec constructs a network-isolated container invocation for docker or podman.
func BuildContainerExec(runtime, image, workDir, innerBin string, innerArgs []string) (string, []string, error) {
	rt := strings.ToLower(strings.TrimSpace(runtime))
	if rt != "docker" && rt != "podman" {
		return "", nil, fmt.Errorf("%w: %q (must be docker or podman)", ErrInvalidSandboxRuntime, runtime)
	}
	img := strings.TrimSpace(image)
	if img == "" {
		img = defaultContainerImage
	}
	args := []string{
		"run", "--rm", "--network=none",
		"-v", workDir + ":/workspace",
		"-w", "/workspace",
		img,
		innerBin,
	}
	args = append(args, innerArgs...)
	return rt, args, nil
}
