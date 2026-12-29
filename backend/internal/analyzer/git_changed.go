package analyzer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// ErrNoChangedFiles 在开启可选 Git 增量扫描但目标范围无任何变更文件时返回
var ErrNoChangedFiles = errors.New("no changed files detected")

// CollectGitChangedFiles 以只读 Git 命令收集相对 projectPath 的变更文件路径
// 返回值统一为斜杠分隔且已去重排序
//
// baseRef 为空时收集工作区已修改、已暂存与未跟踪文件，非空时合并 baseRef...HEAD 变更与当前
// 工作区未提交改动，确保本地尚未提交的修改一并纳入
func CollectGitChangedFiles(ctx context.Context, projectPath, baseRef string, runner Runner) ([]string, error) {
	if runner == nil {
		return nil, fmt.Errorf("git runner is required for changed-file scan")
	}

	absProj, absGitRoot, subPrefix, err := resolveGitRootPrefix(ctx, projectPath, runner)
	if err != nil {
		return nil, err
	}

	seen := make(map[string]struct{})
	addPath := func(raw string) {
		addExistingRepoRelPath(seen, absProj, subPrefix, raw)
	}

	ref := strings.TrimSpace(baseRef)
	if ref != "" {
		if err := collectGitDiffPaths(ctx, absGitRoot, ref, runner, addPath); err != nil {
			return nil, err
		}
	}
	if err := collectGitStatusPaths(ctx, absGitRoot, runner, addPath); err != nil {
		return nil, err
	}

	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	slices.Sort(out)
	if len(out) == 0 {
		if ref != "" {
			return nil, fmt.Errorf("%w compared to %q (use full scan to inspect the whole repository)", ErrNoChangedFiles, ref)
		}
		return nil, fmt.Errorf("%w in working tree (use full scan to inspect the whole repository)", ErrNoChangedFiles)
	}
	return out, nil
}

func resolveGitRootPrefix(ctx context.Context, projectPath string, runner Runner) (absProj, absGitRoot, subPrefix string, err error) {
	absProj, err = filepath.Abs(projectPath)
	if err != nil {
		return "", "", "", fmt.Errorf("resolve project path: %w", err)
	}
	topOut, err := runner.Run(ctx, absProj, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", "", fmt.Errorf("not a git repository (changed-file scan requires Git): %w", err)
	}
	gitRoot := strings.TrimSpace(string(topOut))
	if gitRoot == "" {
		return "", "", "", fmt.Errorf("could not determine git repository root")
	}
	absGitRoot, err = filepath.Abs(gitRoot)
	if err != nil {
		absGitRoot = gitRoot
	}
	if relSub, relErr := filepath.Rel(absGitRoot, absProj); relErr == nil {
		relSub = filepath.ToSlash(relSub)
		if relSub != "." && relSub != "" && !strings.HasPrefix(relSub, "..") {
			subPrefix = relSub + "/"
		}
	}
	return absProj, absGitRoot, subPrefix, nil
}

func addExistingRepoRelPath(seen map[string]struct{}, absProj, subPrefix, raw string) {
	rel := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(raw)), "./")
	if rel == "" {
		return
	}
	if subPrefix != "" {
		if !strings.HasPrefix(rel, subPrefix) {
			return
		}
		rel = strings.TrimPrefix(rel, subPrefix)
	}
	if rel == "" || strings.HasPrefix(rel, "../") {
		return
	}
	info, statErr := os.Stat(filepath.Join(absProj, filepath.FromSlash(rel)))
	if statErr != nil || info.IsDir() {
		return
	}
	seen[rel] = struct{}{}
}

func collectGitDiffPaths(ctx context.Context, absGitRoot, ref string, runner Runner, add func(string)) error {
	diffOut, err := runner.Run(ctx, absGitRoot, "git", "diff", "--name-only", "--diff-filter=ACMR", ref+"...HEAD")
	if err != nil {
		return fmt.Errorf("git diff against %q failed: %w", ref, err)
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(diffOut), "\r\n", "\n"), "\n") {
		add(line)
	}
	return nil
}

func collectGitStatusPaths(ctx context.Context, absGitRoot string, runner Runner, add func(string)) error {
	statusOut, err := runner.Run(ctx, absGitRoot, "git", "status", "--porcelain=v1", "-uall")
	if err != nil {
		return fmt.Errorf("git status failed: %w", err)
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(statusOut), "\r\n", "\n"), "\n") {
		if len(line) < 4 || line[0] == 'D' || line[1] == 'D' {
			continue
		}
		add(parsePorcelainPath(line[3:]))
	}
	return nil
}

// parsePorcelainPath 解析 git status --porcelain=v1 单行中的路径
// 同时兼容重命名条目（old -> new）与引号包裹的路径
func parsePorcelainPath(raw string) string {
	s := strings.TrimSpace(raw)
	if idx := strings.Index(s, " -> "); idx >= 0 {
		s = strings.TrimSpace(s[idx+4:])
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	return s
}

// FilterToPaths 返回仅保留命中 repoAllowed 的文件子集
// repoAllowed 为相对仓库根的斜杠路径集合
//
// 供可选 Git 增量扫描使用，文件级分析器直接收敛到改动文件，多模块子目录会自动拼接
// parentPrefix 后再匹配
func (f *FileSet) FilterToPaths(repoAllowed map[string]struct{}) *FileSet {
	if f == nil || len(repoAllowed) == 0 {
		return f
	}
	kept := make([]FileInfo, 0, len(f.files))
	for _, fi := range f.files {
		repoRel := fi.Rel
		if f.parentPrefix != "" {
			repoRel = f.parentPrefix + "/" + fi.Rel
		}
		if _, ok := repoAllowed[repoRel]; ok {
			kept = append(kept, fi)
		}
	}
	clone := *f
	clone.files = kept
	return &clone
}

// FilterToChangedIssues 将聚合后的问题收敛到本次 Git 变更文件集合
//
// 包级或项目级外部分析器（如 golangci / go vet / tsc）必须按包运行，产出后在这里按文件集合精准过滤，
// 确保增量模式仅报告与改动文件直接相关的告警
func FilterToChangedIssues(issues []Issue, allowed map[string]struct{}) []Issue {
	if len(allowed) == 0 || len(issues) == 0 {
		return issues
	}
	out := make([]Issue, 0, len(issues))
	for _, iss := range issues {
		if iss.File == "" {
			continue
		}
		norm := path.Clean(strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(iss.File)), "./"))
		if _, ok := allowed[norm]; ok {
			out = append(out, iss)
		}
	}
	return out
}
