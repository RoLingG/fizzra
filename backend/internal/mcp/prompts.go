package mcp

import (
	"fmt"
	"strings"
)

const promptFixWorkflowName = "fizzra_fix_workflow"

func promptDefinitions() []PromptDef {
	return []PromptDef{
		{
			Name:        promptFixWorkflowName,
			Description: "Standard deterministic scan -> diagnose -> minimal fix -> verify workflow using Fizzra MCP tools.",
			Arguments: []PromptArgument{
				{
					Name:        "target",
					Description: "Optional project path, ID, or name (defaults to '.').",
					Required:    false,
				},
			},
		},
	}
}

func getPrompt(name string, args map[string]string) (*GetPromptResult, error) {
	if name != promptFixWorkflowName {
		return nil, fmt.Errorf("unknown prompt %q", name)
	}

	target := strings.TrimSpace(args["target"])
	if target == "" {
		target = "."
	}

	body := fmt.Sprintf(`Follow this deterministic code quality workflow for target %q using Fizzra MCP tools:

1. Baseline Scan & Gate Check
   - Call fizzra_scan(path=%q) (or pass project if registered) to get an objective baseline.
   - Call fizzra_gate_status(project=%q) to inspect every failing gate condition.
   - If incomplete=true or noAnalyzerRan=true, report the failed/skipped analyzers immediately instead of assuming the code is clean.

2. Prioritize High-Impact Open Issues
   - Call fizzra_list_issues(project=%q, severities=["critical","error"], statuses=["open"]) first, then warnings if needed.
   - Separate direct code defects from transitive dependency advisories (origin="transitive"). Never fabricate fixes in vendor/lockfiles for transitive findings without checking dependency upgrade paths.

3. Gather Full Deterministic Context Before Editing
   - Call fizzra_get_issue(issueId=...) for each target issue.
   - Inspect sourceContext, rule advice, built-in fix examples, and sameFileIssues.
   - Use your own codebase search/read tools to verify callers, types, tests, and repository conventions (such as AGENTS.md or CLAUDE.md) before editing.

4. Apply Minimal, Idiomatic Edits
   - Fix only the real root cause; avoid unrelated refactoring or breaking exported signatures unless strictly required.
   - If multiple open issues sit in the same file, address them cleanly together when safe.

5. Objective Verification Loop (Mandatory)
   - After editing, ALWAYS call fizzra_verify(issueIds=[...]) to re-run only the affected analyzer(s).
   - Confirm verdict="verified", resolved=true for every target issue, and introducedCount=0.
   - Never claim a fix succeeded if verdict="incomplete" or "still_failing".
   - Once all targeted issues pass, run a final fizzra_scan and fizzra_gate_status if needed to confirm the overall quality gate passes.`, target, target, target, target)

	return &GetPromptResult{
		Description: "Deterministic scan -> diagnose -> minimal fix -> verify workflow for Fizzra MCP.",
		Messages: []PromptMessage{
			{
				Role: "user",
				Content: TextContent{
					Type: "text",
					Text: body,
				},
			},
		},
	}, nil
}
