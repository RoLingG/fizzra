package analyzer

import (
	"bufio"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// defaultSkipDirs 永远不值得扫描的目录
// 构建产物和依赖是已经看过的内容的重复，VCS 元数据根本不是用户代码
var defaultSkipDirs = map[string]bool{
	".git":         true,
	".idea":        true,
	".vscode":      true,
	".github":      false, // keep: workflow files are reviewed
	"node_modules": true,
	"vendor":       true,
	"dist":         true,
	"build":        true,
	"bin":          true,
	"tmp":          true,
	".cache":       true,
	".next":        true,
	"coverage":     true,
	"testdata":     false, // keep: rules may target testdata explicitly
	"_tools":       true,
	".tools":       true,
}

// FileSet 是项目树的、尊重忽略规则的视图
//
// 只遍历一次并复用结果很重要，一个有五千个文件的项目否则会被每个分析器各遍历
// 一遍，而指标分析器反正需要文件内容
type FileSet struct {
	root  string
	files []FileInfo
	// parentPrefix 当本 FileSet 对应仓库内的某个子模块目录时，记录相对仓库根的斜杠前缀（如 "frontend"）
	parentPrefix string
	// parentIgnores 保存来自仓库根及祖先目录的 .gitignore 规则，按仓库根相对路径求值
	parentIgnores []ignoreRule
	// parentCustomIgnores 保存项目级自定义忽略规则（IgnorePaths），按仓库根相对路径求值
	parentCustomIgnores []ignoreRule
	// ignores 保存按加载顺序排列的模块内 .gitignore 规则（模块根目录与嵌套子目录）
	ignores []ignoreRule
	// customIgnores 保存直接挂载在本根目录上的自定义忽略规则（单模块根目录模式）
	customIgnores []ignoreRule
	// excludedSubdirs 记录父模块应跳过的子模块相对路径，防止同一文件在多模块扫描中被重复计数
	excludedSubdirs []string
}

// ignoreRule 表示一条已归一化的忽略规则（支持 gitignore 的常用子集）
type ignoreRule struct {
	// baseDir 为该规则所在目录相对仓库根的路径，根 .gitignore 为空串
	baseDir string
	// pattern 已去掉前导 !、/ 和尾随 / 的归一化匹配模式
	pattern string
	negated bool
	dirOnly bool
	// anchored 为 true 表示必须从 baseDir 起点匹配，不能按裸段名在任意深度匹配
	anchored bool
}

// FileInfo 描述集合中的一个文件
type FileInfo struct {
	// Abs 绝对路径
	Abs string
	// Rel 相对项目根目录、以斜杠分隔的路径
	Rel string
	// Ext 含点号且为小写（".go"）
	Ext string
	// Size 文件大小，单位为字节
	Size int64
}

// NewFileSet 遍历 root 并收集值得分析的文件
func NewFileSet(root string) (*FileSet, error) {
	return NewFileSetWithIgnores(root, nil)
}

// NewFileSetWithIgnores 遍历 root 并应用 .gitignore 与项目级自定义忽略规则
func NewFileSetWithIgnores(root string, extraIgnores []string) (*FileSet, error) {
	return NewSubFileSet(root, ".", extraIgnores, nil)
}

// NewSubFileSet 为仓库内的指定模块目录构建 FileSet
//
// 当 modRel 为 "." 时，遍历 repoRoot 本身，并通过 excludeSubdirs 剔除已声明为独立子模块的子目录；
// 当 modRel 为子目录（如 "frontend"）时，遍历该子目录并自动继承仓库根及祖先目录的 .gitignore
// 与项目级 extraIgnores，保证子模块遵守同一套忽略口径
func NewSubFileSet(repoRoot, modRel string, extraIgnores []string, excludeSubdirs []string) (*FileSet, error) {
	absRepo, err := filepath.Abs(repoRoot)
	if err != nil {
		return nil, err
	}

	normMod, _ := normalizeRelPath(modRel)
	absRoot := absRepo
	if normMod != "" {
		absRoot = filepath.Join(absRepo, filepath.FromSlash(normMod))
	}
	if _, err := os.Stat(absRoot); err != nil {
		return nil, err
	}

	set := newInitializedFileSet(absRepo, absRoot, normMod, extraIgnores, excludeSubdirs)
	if err := set.walk(absRoot); err != nil {
		return nil, err
	}

	sort.Slice(set.files, func(i, j int) bool { return set.files[i].Rel < set.files[j].Rel })
	return set, nil
}

func newInitializedFileSet(absRepo, absRoot, normMod string, extraIgnores, excludeSubdirs []string) *FileSet {
	var custom []ignoreRule
	for _, raw := range extraIgnores {
		if r, ok := parseIgnoreRule(strings.ReplaceAll(raw, "\\", "/"), ""); ok {
			custom = append(custom, r)
		}
	}

	cleanedExcludes := make([]string, 0, len(excludeSubdirs))
	for _, ex := range excludeSubdirs {
		if normEx, _ := normalizeRelPath(ex); normEx != "" {
			cleanedExcludes = append(cleanedExcludes, normEx)
		}
	}

	set := &FileSet{
		root:            absRoot,
		ignores:         readGitignore(absRoot, ""),
		excludedSubdirs: cleanedExcludes,
	}
	if normMod == "" {
		set.customIgnores = custom
	} else {
		set.parentPrefix = normMod
		set.parentIgnores = readAncestorGitignores(absRepo, normMod)
		set.parentCustomIgnores = custom
	}
	return set
}

func (f *FileSet) walk(absRoot string) error {
	return filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}

		rel, relErr := filepath.Rel(absRoot, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}

		if d.IsDir() {
			if f.isExcludedSubdir(rel) || shouldSkipDir(d.Name(), rel) || f.matchesIgnoreRules(rel, true) {
				return fs.SkipDir
			}
			if nested := readGitignore(path, rel); len(nested) > 0 {
				f.ignores = append(f.ignores, nested...)
			}
			return nil
		}
		if !d.Type().IsRegular() || f.matchesIgnoreRules(rel, false) {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return nil
		}
		f.files = append(f.files, FileInfo{
			Abs: path, Rel: rel, Ext: strings.ToLower(filepath.Ext(path)), Size: info.Size(),
		})
		return nil
	})
}

// readAncestorGitignores 按从外到内的顺序加载仓库根到子模块父目录之间的所有 .gitignore
func readAncestorGitignores(absRepo, normMod string) []ignoreRule {
	rules := readGitignore(absRepo, "")
	parts := strings.Split(normMod, "/")
	// 不加载末段（子模块目录自身），该目录的 .gitignore 由 set.ignores 直接加载
	for i := 1; i < len(parts); i++ {
		base := strings.Join(parts[:i], "/")
		dir := filepath.Join(absRepo, filepath.FromSlash(base))
		if nested := readGitignore(dir, base); len(nested) > 0 {
			rules = append(rules, nested...)
		}
	}
	return rules
}

// isExcludedSubdir 报告相对路径是否落在被划归到子模块的目录中
func (f *FileSet) isExcludedSubdir(norm string) bool {
	for _, ex := range f.excludedSubdirs {
		if norm == ex || strings.HasPrefix(norm, ex+"/") {
			return true
		}
	}
	return false
}

// Root 项目的绝对根目录
func (f *FileSet) Root() string { return f.root }

// All 返回集合中的所有文件
func (f *FileSet) All() []FileInfo { return f.files }

// WithExt 返回带有所给任一扩展名的文件（扩展名含前导点）
func (f *FileSet) WithExt(exts ...string) []FileInfo {
	want := make(map[string]bool, len(exts))
	for _, e := range exts {
		want[strings.ToLower(e)] = true
	}
	out := make([]FileInfo, 0, len(f.files))
	for _, fi := range f.files {
		if want[fi.Ext] {
			out = append(out, fi)
		}
	}
	return out
}

// GoFiles 返回 Go 源文件，含测试
func (f *FileSet) GoFiles() []FileInfo { return f.WithExt(".go") }

// TestFiles 返回 Go 测试文件
func (f *FileSet) TestFiles() []FileInfo {
	var out []FileInfo
	for _, fi := range f.files {
		if fi.Ext == ".go" && strings.HasSuffix(fi.Rel, "_test.go") {
			out = append(out, fi)
		}
	}
	return out
}

// NonTestGoFiles 返回非测试的 Go 文件
func (f *FileSet) NonTestGoFiles() []FileInfo {
	var out []FileInfo
	for _, fi := range f.files {
		if fi.Ext == ".go" && !strings.HasSuffix(fi.Rel, "_test.go") {
			out = append(out, fi)
		}
	}
	return out
}

// Exists 报告某路径（文件或目录）相对根目录是否存在
func (f *FileSet) Exists(rel string) bool {
	_, err := os.Stat(filepath.Join(f.root, filepath.FromSlash(rel)))
	return err == nil
}

// IsIgnored 报告某路径是否应被忽略（命中默认跳过目录、.gitignore 或项目自定义忽略规则）
//
// 供外部 linter（如 gitleaks dir）与引擎兜底过滤复用，保证外部分析器与内置 FileSet
// 遵循同一套忽略口径
func (f *FileSet) IsIgnored(rel string) bool {
	if f == nil {
		return false
	}
	if filepath.IsAbs(rel) && f.root != "" {
		if r, err := filepath.Rel(f.root, rel); err == nil && !strings.HasPrefix(r, "..") {
			rel = r
		}
	}
	norm, isDir := normalizeRelPath(rel)
	if norm == "" {
		return false
	}
	if hasDefaultSkipDir(norm, isDir) {
		return true
	}
	return f.matchesIgnoreRules(norm, isDir)
}

// FilterOutIgnoredIssues 剔除指向已忽略路径的问题，保留业务代码与项目级发现（File 为空）
func FilterOutIgnoredIssues(files *FileSet, issues []Issue) []Issue {
	if files == nil || len(issues) == 0 {
		return issues
	}
	out := make([]Issue, 0, len(issues))
	for _, issue := range issues {
		if issue.File != "" && files.IsIgnored(issue.File) {
			continue
		}
		out = append(out, issue)
	}
	return out
}

// Read 返回集合中某文件的内容，上限为 maxBytes，以约束病态输入下的内存占用
func (f *FileSet) Read(fi FileInfo, maxBytes int64) ([]byte, error) {
	if maxBytes > 0 && fi.Size > maxBytes {
		fh, err := os.Open(fileiPath(fi))
		if err != nil {
			return nil, err
		}
		// 只读文件，关闭失败不影响已经读出的内容
		defer func() { _ = fh.Close() }()
		buf := make([]byte, maxBytes)
		n, err := fh.Read(buf)
		if err != nil && n == 0 {
			return nil, err
		}
		return buf[:n], nil
	}
	return os.ReadFile(fileiPath(fi))
}

func fileiPath(fi FileInfo) string { return fi.Abs }

func shouldSkipDir(name, rel string) bool {
	if skip, ok := defaultSkipDirs[name]; ok {
		return skip
	}
	if name == "frontend" && rel != "frontend" {
		return false
	}
	return false
}

// hasDefaultSkipDir 检查相对路径中是否包含 defaultSkipDirs 定义的跳过目录段
//
// 对文件路径只检查父目录段（避免误伤与目录同名的普通文件），对目录路径则包含末段
func hasDefaultSkipDir(norm string, isDir bool) bool {
	parts := strings.Split(norm, "/")
	limit := len(parts) - 1
	if isDir {
		limit = len(parts)
	}
	for i := 0; i < limit; i++ {
		if skip, ok := defaultSkipDirs[parts[i]]; ok && skip {
			return true
		}
	}
	return false
}

// normalizeRelPath 统一斜杠与前导 ./，并返回原始路径是否以 / 结尾（指示目录）
func normalizeRelPath(rel string) (string, bool) {
	s := strings.TrimSpace(rel)
	if s == "" {
		return "", false
	}
	s = strings.ReplaceAll(s, "\\", "/")
	isDir := strings.HasSuffix(s, "/")
	for strings.HasPrefix(s, "./") {
		s = strings.TrimPrefix(s, "./")
	}
	s = strings.TrimPrefix(s, "/")
	s = strings.TrimSuffix(s, "/")
	if s == "." {
		return "", isDir
	}
	return s, isDir
}

// readGitignore 在存在时从 dir/.gitignore 加载忽略规则
func readGitignore(dir, baseDir string) []ignoreRule {
	fh, err := os.Open(filepath.Join(dir, ".gitignore"))
	if err != nil {
		return nil
	}
	// 只读文件，关闭失败不影响已经读出的内容
	defer func() { _ = fh.Close() }()

	var rules []ignoreRule
	scanner := bufio.NewScanner(fh)
	for scanner.Scan() {
		if r, ok := parseIgnoreRule(scanner.Text(), baseDir); ok {
			rules = append(rules, r)
		}
	}
	return rules
}

// parseIgnoreRule 解析单条 gitignore / 自定义忽略模式
func parseIgnoreRule(raw, baseDir string) (ignoreRule, bool) {
	line := strings.TrimSpace(raw)
	if line == "" || strings.HasPrefix(line, "#") {
		return ignoreRule{}, false
	}

	var r ignoreRule
	r.baseDir = baseDir

	if strings.HasPrefix(line, "!") {
		r.negated = true
		line = strings.TrimPrefix(line, "!")
	}
	if line == "" {
		return ignoreRule{}, false
	}

	if strings.HasSuffix(line, "/") {
		r.dirOnly = true
		line = strings.TrimSuffix(line, "/")
	}
	if strings.HasPrefix(line, "/") {
		r.anchored = true
		line = strings.TrimPrefix(line, "/")
	}
	if line == "" {
		return ignoreRule{}, false
	}
	// 按 gitignore 规范，包含内部斜杠的模式同样锚定到所在目录根
	if strings.Contains(line, "/") {
		r.anchored = true
	}
	r.pattern = line
	return r, true
}

// matchesIgnoreRules 按规则顺序求值，先应用祖先与局部 .gitignore，再应用项目自定义规则
// 后面的否定规则（!）可以重新放行先前命中的路径
func (f *FileSet) matchesIgnoreRules(norm string, isDir bool) bool {
	if norm == "" {
		return false
	}
	if len(f.parentIgnores) == 0 && len(f.ignores) == 0 &&
		len(f.parentCustomIgnores) == 0 && len(f.customIgnores) == 0 {
		return false
	}
	repoRel := norm
	if f.parentPrefix != "" {
		repoRel = f.parentPrefix + "/" + norm
	}

	ignored := false
	for _, rule := range f.parentIgnores {
		if rule.matches(repoRel, isDir) {
			ignored = !rule.negated
		}
	}
	for _, rule := range f.ignores {
		if rule.matches(norm, isDir) {
			ignored = !rule.negated
		}
	}
	for _, rule := range f.parentCustomIgnores {
		if rule.matches(repoRel, isDir) {
			ignored = !rule.negated
		}
	}
	for _, rule := range f.customIgnores {
		if rule.matches(norm, isDir) {
			ignored = !rule.negated
		}
	}
	return ignored
}

// matches 报告单条规则是否命中相对路径 norm
func (r ignoreRule) matches(norm string, isDir bool) bool {
	target := norm
	if r.baseDir != "" {
		prefix := r.baseDir + "/"
		if !strings.HasPrefix(norm, prefix) {
			return false
		}
		target = strings.TrimPrefix(norm, prefix)
	}
	if target == "" {
		return false
	}

	// 构造祖先目录列表（不含自身）：dirOnly 规则和正向规则可通过祖先目录命中其下所有文件
	parts := strings.Split(target, "/")
	if r.dirOnly || !r.negated {
		for i := 1; i < len(parts); i++ {
			ancestor := strings.Join(parts[:i], "/")
			if matchIgnoreTarget(r.pattern, r.anchored, ancestor) {
				return true
			}
		}
	}
	if r.dirOnly && !isDir {
		return false
	}
	return matchIgnoreTarget(r.pattern, r.anchored, target)
}

func matchIgnoreTarget(pattern string, anchored bool, target string) bool {
	if anchored {
		return matchPathGlob(pattern, target)
	}
	return matchPathGlob(pattern, target) || matchPathGlob(pattern, path.Base(target))
}

// matchPathGlob 支持单段通配符（*、?、[...]）与多段 ** 通配符的路径匹配
func matchPathGlob(pattern, target string) bool {
	if !strings.Contains(pattern, "**") {
		ok, err := path.Match(pattern, target)
		return err == nil && ok
	}
	return matchGlobSegments(strings.Split(pattern, "/"), strings.Split(target, "/"))
}

func matchGlobSegments(pat, segs []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			for len(pat) > 1 && pat[1] == "**" {
				pat = pat[1:]
			}
			if len(pat) == 1 {
				return true
			}
			for i := 0; i <= len(segs); i++ {
				if matchGlobSegments(pat[1:], segs[i:]) {
					return true
				}
			}
			return false
		}
		if len(segs) == 0 {
			return false
		}
		ok, err := path.Match(pat[0], segs[0])
		if err != nil || !ok {
			return false
		}
		pat = pat[1:]
		segs = segs[1:]
	}
	return len(segs) == 0
}
