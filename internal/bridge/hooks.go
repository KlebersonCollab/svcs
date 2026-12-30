package bridge

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed assets/svcs-hook.js
var embeddedSVCSHookJS []byte

func defaultSVCSHookEntries() map[string]any {
	return map[string]any{
		"svcs-workflow-gate": map[string]any{
			"enabled": true,
			"SessionStart": []map[string]any{
				{
					"type":    "command",
					"command": "node scripts/svcs-hook.js session-start",
					"timeout": 10,
				},
			},
		},
		"svcs-namespace-commit-gate": map[string]any{
			"enabled": true,
			"PreToolUse": []map[string]any{
				{
					"matcher": "run_command",
					"hooks": []map[string]any{
						{
							"type":    "command",
							"command": "node scripts/svcs-hook.js pre-tool-use",
							"timeout": 10,
						},
					},
				},
				{
					"matcher": "edit_file",
					"hooks": []map[string]any{
						{
							"type":    "command",
							"command": "node scripts/svcs-hook.js pre-tool-use",
							"timeout": 10,
						},
					},
				},
				{
					"matcher": "write_file",
					"hooks": []map[string]any{
						{
							"type":    "command",
							"command": "node scripts/svcs-hook.js pre-tool-use",
							"timeout": 10,
						},
					},
				},
			},
		},
		"svcs-sync-stop-gate": map[string]any{
			"enabled": true,
			"Stop": []map[string]any{
				{
					"type":    "command",
					"command": "node scripts/svcs-hook.js stop",
					"timeout": 10,
				},
			},
		},
	}
}

func installDefaultHooks(repoDir string) error {
	scriptPath := filepath.Join(repoDir, ".agents", "scripts", "svcs-hook.js")
	if err := os.MkdirAll(filepath.Dir(scriptPath), 0o755); err != nil {
		return fmt.Errorf("mkdir .agents/scripts: %w", err)
	}
	if err := os.WriteFile(scriptPath, embeddedSVCSHookJS, 0o644); err != nil {
		return fmt.Errorf("write svcs-hook.js: %w", err)
	}

	hooksPath := filepath.Join(repoDir, ".agents", "hooks.json")
	merged := make(map[string]any)
	if raw, err := os.ReadFile(hooksPath); err == nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, &merged); err != nil {
			return fmt.Errorf("parse existing .agents/hooks.json: %w", err)
		}
	} else if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read .agents/hooks.json: %w", err)
	}

	for k, v := range defaultSVCSHookEntries() {
		if _, exists := merged[k]; !exists {
			merged[k] = v
		}
	}

	out, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal .agents/hooks.json: %w", err)
	}
	out = append(out, '\n')
	if err := os.WriteFile(hooksPath, out, 0o644); err != nil {
		return fmt.Errorf("write .agents/hooks.json: %w", err)
	}
	return nil
}
