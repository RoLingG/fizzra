package analyzer

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
)

// 统一多渠道外部工具发现，供所有外部二进制分析器共用
//
// Fizzra 发布的定位是单文件程序，但不同语言生态的外部检查器安装方式各异。
// 既有包管理器（npm、go install、cargo、pip、dotnet），也有直接从 GitHub Releases
// 下载的单文件二进制（gitleaks、osv-scanner、phpstan.phar）或解压目录
// （pmd-bin-*、spotbugs-*、cppcheck）。
//
// 本文件把所有工具的查找渠道统一成一套可预期的顺序，让用户无需修改系统 PATH，
// 只要把下载好的二进制或解压目录放进任一受支持位置即可直接使用。
//
// 全局渠道（ExecRunner.LookPath）按以下顺序查找：
//
//   - 系统 PATH
//   - 自定义工具目录，来自 fizzra.yaml 的 scan.toolDirs 或系统页设置，目录内最多查 3 层子目录
//   - FIZZRA_TOOLS_DIR 环境变量指向的目录，支持按系统路径分隔符拆分多个目录，目录内最多查 3 层子目录
//   - fizzra 可执行文件所在目录及当前工作目录的自身目录、bin/，以及 2 层内名为 tools、_tools 或 .tools 的目录
//   - 单工具目录环境变量 FIZZRA_<TOOL>_HOME，如 FIZZRA_PMD_HOME、FIZZRA_OSV_SCANNER_HOME
//   - 常见语言包管理器用户级 bin 目录 fallback，覆盖 GOBIN、GOPATH/bin、~/go/bin、~/.cargo/bin、~/.dotnet/tools、Windows %APPDATA%\npm、Python Scripts 与 ~/.local/bin
//
// 项目级渠道（ResolveTool 与 ReadinessInProject）按以下顺序查找：
//
//   - <projectPath> 下 2 层内名为 tools、_tools 或 .tools 的目录，目录内最多查 3 层解压子目录
//   - <projectPath>/bin/
//   - <projectPath>/ 根目录下的单文件二进制
//   - <projectPath>/node_modules/.bin/

// executablePath 作为包内可替换钩子，方便单元测试隔离 fizzra 自身可执行文件所在目录
var executablePath = os.Executable

// workingDir 作为包内可替换钩子，方便单元测试隔离当前工作目录
var workingDir = os.Getwd

var (
	extraToolDirsMu sync.RWMutex
	extraToolDirs   []string
)

// SetExtraToolDirs 设置全局自定义工具目录，来源为 fizzra.yaml 的 scan.toolDirs 或系统页设置
//
// 会对输入做去空白、去重与路径归一，空切片表示清空自定义目录
func SetExtraToolDirs(dirs []string) {
	cleaned := make([]string, 0, len(dirs))
	seen := make(map[string]bool, len(dirs))
	for _, raw := range dirs {
		d := expandToolDir(raw)
		if d == "" {
			continue
		}
		key := canonicalDirKey(d)
		if seen[key] {
			continue
		}
		seen[key] = true
		cleaned = append(cleaned, d)
	}
	extraToolDirsMu.Lock()
	extraToolDirs = cleaned
	extraToolDirsMu.Unlock()
}

// ExtraToolDirs 返回当前生效的全局自定义工具目录副本
func ExtraToolDirs() []string {
	extraToolDirsMu.RLock()
	defer extraToolDirsMu.RUnlock()
	out := make([]string, len(extraToolDirs))
	copy(out, extraToolDirs)
	return out
}

const (
	// maxNamedToolDirDepth 在启动目录或项目目录内按名字找 tools、_tools、.tools 时的最大向下层数
	maxNamedToolDirDepth = 2
	// maxInsideToolDirDepth 在已确认的工具目录内查找解压子目录的最大层数，覆盖 pmd-bin-*/bin/ 及多层发行包
	maxInsideToolDirDepth = 3
)

// findGlobalTool 按全部全局渠道查找外部工具，先查 PATH 再走扩展渠道
func findGlobalTool(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return findGlobalToolFallback(name)
}

// findGlobalToolFallback 在系统 PATH 之外的全局渠道查找外部工具
func findGlobalToolFallback(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	// 带路径分隔符的显式路径不做目录搜索
	if strings.ContainsAny(name, `/\`) {
		if isRunnableTool(name) {
			return name
		}
		return ""
	}

	// 先查配置或系统页指定的自定义工具目录，支持直接放二进制及最多 3 层解压子目录
	for _, dir := range ExtraToolDirs() {
		if p := searchToolDirDepth(dir, name, maxInsideToolDirDepth); p != "" {
			return p
		}
	}

	// 再查 FIZZRA_TOOLS_DIR，支持多目录以及最多 3 层解压子目录与 bin/
	if raw := strings.TrimSpace(os.Getenv("FIZZRA_TOOLS_DIR")); raw != "" {
		for _, dir := range filepath.SplitList(raw) {
			if dir = expandToolDir(dir); dir != "" {
				if p := searchToolDirDepth(dir, name, maxInsideToolDirDepth); p != "" {
					return p
				}
			}
		}
	}

	// 接着查 fizzra 可执行文件所在目录与当前工作目录，避免 go run 把二进制放进临时目录时漏检
	// 两个根目录都会扫描 2 层内名为 tools、_tools 或 .tools 的目录以及同级 bin/
	var exeDir string
	if exe, err := executablePath(); err == nil && exe != "" {
		exeDir = filepath.Clean(filepath.Dir(exe))
		if p := searchFlatDir(exeDir, name); p != "" {
			return p
		}
		for _, dir := range findNamedToolDirs(exeDir, maxNamedToolDirDepth) {
			if p := searchToolDirDepth(dir, name, maxInsideToolDirDepth); p != "" {
				return p
			}
		}
		if p := searchFlatDir(filepath.Join(exeDir, "bin"), name); p != "" {
			return p
		}
	}
	if cwd, err := workingDir(); err == nil && cwd != "" {
		cwd = filepath.Clean(cwd)
		if exeDir == "" || canonicalDirKey(cwd) != canonicalDirKey(exeDir) {
			for _, dir := range findNamedToolDirs(cwd, maxNamedToolDirDepth) {
				if p := searchToolDirDepth(dir, name, maxInsideToolDirDepth); p != "" {
					return p
				}
			}
			if p := searchFlatDir(filepath.Join(cwd, "bin"), name); p != "" {
				return p
			}
		}
	}

	// 再查单工具目录环境变量 FIZZRA_<TOOL>_HOME
	// 兼容 PMD、SpotBugs、Cppcheck、PHPStan，同时对 osv-scanner、gitleaks 等所有工具自动生效
	if envKey := toolHomeEnvName(name); envKey != "" {
		if home := expandToolDir(os.Getenv(envKey)); home != "" {
			if p := searchToolDirDepth(home, name, maxInsideToolDirDepth); p != "" {
				return p
			}
		}
	}

	// 最后用常见包管理器用户 bin 目录 fallback，避免装了工具却漏配 PATH
	for _, dir := range userPackageBinDirs() {
		if p := searchFlatDir(dir, name); p != "" {
			return p
		}
	}

	return ""
}

// findProjectTool 在被扫描项目目录内查找本地携带的外部工具
//
// 支持 <project> 下 2 层内名为 tools、_tools 或 .tools 的目录（目录内最多查 3 层解压子目录），
// 以及 <project>/bin/、<project>/ 根目录和 <project>/node_modules/.bin/
func findProjectTool(projectPath string, names ...string) string {
	projectPath = strings.TrimSpace(projectPath)
	if projectPath == "" {
		return ""
	}
	namedDirs := findNamedToolDirs(projectPath, maxNamedToolDirDepth)
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" || strings.ContainsAny(name, `/\`) {
			continue
		}
		for _, dir := range namedDirs {
			if p := searchToolDirDepth(dir, name, maxInsideToolDirDepth); p != "" {
				return p
			}
		}
		if p := searchFlatDir(filepath.Join(projectPath, "bin"), name); p != "" {
			return p
		}
		if p := searchFlatDir(projectPath, name); p != "" {
			return p
		}
		if p := searchFlatDir(filepath.Join(projectPath, "node_modules", ".bin"), name); p != "" {
			return p
		}
	}
	return ""
}

// ResolveTool 先查全局多渠道再查项目本地目录，返回外部工具的真实可执行路径
//
// 全局阶段通过 actx.Runner.LookPath 执行，生产环境自动享有 PATH、FIZZRA_TOOLS_DIR、
// fizzra 工具目录、FIZZRA_*_HOME 与用户包目录的查找和 cache，单元测试里也能被假 Runner 拦截
func ResolveTool(actx *Context, names ...string) (string, error) {
	if actx != nil && actx.Runner != nil {
		if p, err := LookCandidates(actx.Runner, names...); err == nil {
			return p, nil
		}
	}
	if actx != nil && actx.ProjectPath != "" {
		if p := findProjectTool(actx.ProjectPath, names...); p != "" {
			return p, nil
		}
	}
	if actx != nil && actx.Runner != nil {
		return LookCandidates(actx.Runner, names...)
	}
	return "", ErrToolUnavailable(strings.Join(names, ", "))
}

// projectProvidesAnalyzer 判断被扫描项目目录自身是否提供了分析器所需的工具
//
// 仅当至少有一个必需工具真实命中项目目录时才返回 true，避免在空目录或单元测试里
// 覆盖外部注入的 Availability 探测结果
func projectProvidesAnalyzer(an Analyzer, requires []string, projectPath string) bool {
	if an == nil || strings.TrimSpace(projectPath) == "" {
		return false
	}

	if p, ok := an.(Probeable); ok {
		for _, cmd := range p.ProbeCommands() {
			if len(cmd) == 0 {
				continue
			}
			if findProjectTool(projectPath, cmd[0]) != "" {
				return true
			}
		}
	}

	if len(requires) == 0 {
		return false
	}
	foundInProject := false
	for _, req := range requires {
		if findProjectTool(projectPath, req) != "" {
			foundInProject = true
			continue
		}
		if findGlobalTool(req) != "" {
			continue
		}
		return false
	}
	return foundInProject
}

// searchToolDir 在工具目录内查找目标二进制，默认向内查 3 层子目录
func searchToolDir(dir, name string) string {
	return searchToolDirDepth(dir, name, maxInsideToolDirDepth)
}

// searchToolDirDepth 在已确认的工具目录内有限递归查找目标二进制
// 每一层先查当前目录与当前目录的 bin/，再进入非噪声子目录，最多递归 maxDepth 层
func searchToolDirDepth(dir, name string, maxDepth int) string {
	if dir == "" {
		return ""
	}
	if p := searchFlatDir(dir, name); p != "" {
		return p
	}
	if p := searchFlatDir(filepath.Join(dir, "bin"), name); p != "" {
		return p
	}
	if maxDepth <= 0 {
		return ""
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if skipInsideToolDir(e.Name()) {
			continue
		}
		subPath := filepath.Join(dir, e.Name())
		if p := searchToolDirDepth(subPath, name, maxDepth-1); p != "" {
			return p
		}
	}
	return ""
}

// isNamedToolDir 判断目录名是否是约定的工具目录名（tools、_tools 或 .tools）
func isNamedToolDir(base string) bool {
	switch strings.ToLower(base) {
	case "tools", "_tools", ".tools":
		return true
	default:
		return false
	}
}

// findNamedToolDirs 在 root 下最多向下扫描 maxDepth 层，收集所有名为 tools、_tools 或 .tools 的目录
//
// 仅认约定的工具目录名并跳过常见依赖与构建噪声目录，兼顾开箱即用与性能安全，
// 避免全树递归遍历大仓或误执行源码测试目录里的任意二进制
func findNamedToolDirs(root string, maxDepth int) []string {
	if root == "" || maxDepth <= 0 {
		return nil
	}
	var found []string
	seen := map[string]bool{}
	add := func(p string) {
		p = filepath.Clean(p)
		k := canonicalDirKey(p)
		if !seen[k] {
			seen[k] = true
			found = append(found, p)
		}
	}

	// 第 1 层按固定顺序（tools、_tools、.tools）检查，保证返回顺序稳定
	for _, name := range []string{"tools", "_tools", ".tools"} {
		cand := filepath.Join(root, name)
		if info, err := os.Stat(cand); err == nil && info.IsDir() {
			add(cand)
		}
	}
	if maxDepth == 1 {
		return found
	}

	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			sub := filepath.Join(dir, name)
			if isNamedToolDir(name) {
				add(sub)
				continue
			}
			if depth >= maxDepth || skipScanSubdir(name) {
				continue
			}
			walk(sub, depth+1)
		}
	}
	walk(root, 1)
	return found
}

// skipScanSubdir 过滤在项目或工作目录做 2 层浅扫描时不会存放外部工具的噪声目录
func skipScanSubdir(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	switch strings.ToLower(name) {
	case "node_modules", "vendor", "dist", "build", "target", "out", "coverage",
		"__pycache__", "venv", "env", "bin", "obj", "pkg", "testdata", "fixtures":
		return true
	default:
		return false
	}
}

// skipInsideToolDir 过滤解压式工具包内部的非可执行目录，如头文件、JAR 库、源码和许可证目录
func skipInsideToolDir(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, ".dist-info") || strings.HasSuffix(lower, ".egg-info") {
		return true
	}
	switch lower {
	case "node_modules", "bin", "lib", "libs", "include", "src", "docs", "doc",
		"conf", "config", "sbom", "plugin", "plugins", "licenses", "license", "__pycache__":
		return true
	default:
		return false
	}
}

// expandToolDir 清理目录字符串并展开开头的 ~
func expandToolDir(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if s == "~" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Clean(home)
		}
	} else if strings.HasPrefix(s, "~/") || strings.HasPrefix(s, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			s = filepath.Join(home, s[2:])
		}
	}
	return filepath.Clean(s)
}

func canonicalDirKey(dir string) string {
	cleaned := filepath.Clean(dir)
	if runtime.GOOS == "windows" {
		return strings.ToLower(cleaned)
	}
	return cleaned
}

// searchFlatDir 只检查 dir 这一层目录内是否存在可执行的 name 候选文件
func searchFlatDir(dir, name string) string {
	if dir == "" {
		return ""
	}
	for _, cand := range toolFileCandidates(name) {
		full := filepath.Join(dir, cand)
		if isRunnableTool(full) {
			return full
		}
	}
	return ""
}

// toolFileCandidates 为给定命令名展开当前平台的可执行文件候选名
func toolFileCandidates(name string) []string {
	if filepath.Ext(name) != "" {
		return []string{name}
	}
	if runtime.GOOS == "windows" {
		return []string{name + ".exe", name + ".cmd", name + ".bat", name + ".com"}
	}
	return []string{name}
}

// isRunnableTool 判断给定路径是否是可运行的普通文件
func isRunnableTool(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	if strings.EqualFold(filepath.Ext(path), ".phar") {
		return true
	}
	if runtime.GOOS == "windows" {
		ext := strings.ToLower(filepath.Ext(path))
		return ext == ".exe" || ext == ".cmd" || ext == ".bat" || ext == ".com"
	}
	return info.Mode()&0o111 != 0
}

// toolHomeEnvName 将工具名规范化为统一的 FIZZRA_<TOOL>_HOME 环境变量名
// 例如 "pmd.bat" 转为 "FIZZRA_PMD_HOME"，"osv-scanner" 转为 "FIZZRA_OSV_SCANNER_HOME"
func toolHomeEnvName(name string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	base = strings.TrimSpace(base)
	if base == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString("FIZZRA_")
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r - ('a' - 'A'))
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	b.WriteString("_HOME")
	return b.String()
}

// userPackageBinDirs 返回去重后的常见语言包管理器用户级默认二进制目录
func userPackageBinDirs() []string {
	var dirs []string
	add := func(d string) {
		d = strings.TrimSpace(d)
		if d == "" {
			return
		}
		d = filepath.Clean(d)
		if !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}

	// Go 默认二进制目录，按 GOBIN、GOPATH/bin 顺序收集
	if gobin := os.Getenv("GOBIN"); gobin != "" {
		add(gobin)
	}
	if gopath := os.Getenv("GOPATH"); gopath != "" {
		for _, entry := range filepath.SplitList(gopath) {
			if strings.TrimSpace(entry) != "" {
				add(filepath.Join(entry, "bin"))
			}
		}
	}

	// Cargo 自定义安装目录
	if cargoHome := os.Getenv("CARGO_HOME"); cargoHome != "" {
		add(filepath.Join(cargoHome, "bin"))
	}

	if home, err := os.UserHomeDir(); err == nil && home != "" {
		add(filepath.Join(home, "go", "bin"))
		add(filepath.Join(home, ".cargo", "bin"))
		add(filepath.Join(home, ".dotnet", "tools"))
		// uv、pipx 与 pip --user 都会把单文件工具（如 ty、ruff、bandit）放进 ~/.local/bin，Windows 亦然
		add(filepath.Join(home, ".local", "bin"))
	}

	// Windows 下的 npm 全局目录与 Python 各版本 Scripts 目录
	if runtime.GOOS == "windows" {
		if appData := os.Getenv("APPDATA"); appData != "" {
			add(filepath.Join(appData, "npm"))
			addPythonScriptsDirs(filepath.Join(appData, "Python"), add)
		}
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			addPythonScriptsDirs(filepath.Join(localAppData, "Programs", "Python"), add)
		}
	}

	return dirs
}

// addPythonScriptsDirs 扫描指定 Python 父目录下各版本的 Scripts/ 子目录，如 Python312/Scripts
func addPythonScriptsDirs(parent string, add func(string)) {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(e.Name()), "python") {
			continue
		}
		scripts := filepath.Join(parent, e.Name(), "Scripts")
		if info, err := os.Stat(scripts); err == nil && info.IsDir() {
			add(scripts)
		}
	}
}
