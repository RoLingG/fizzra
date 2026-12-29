package service

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/rolingg/fizzra/backend/internal/analyzer"
	"github.com/rolingg/fizzra/backend/internal/config"
)

// SystemInfo 汇总服务器信息，供关于页面和命令行使用
type SystemInfo struct {
	Version   string `json:"version"`
	Mode      string `json:"mode"`
	Database  string `json:"database"`
	Workspace string `json:"workspace"`
	// WorkDir 是当前服务进程的工作目录，供面板说明相对路径基准及作为目录浏览器默认起点
	WorkDir      string                         `json:"workDir"`
	ConfigFile   string                         `json:"configFile"`
	Running      int                            `json:"runningTasks"`
	Analyzers    []analyzer.AnalyzerReadiness   `json:"analyzers"`
	Tools        map[string]analyzer.ToolStatus `json:"tools"`
	RuleCount    int                            `json:"ruleCount"`
	ProjectCount int                            `json:"projectCount"`
	// Offline 表示分析器是否被禁止联网
	//
	// 暴露它是为了让面板显示该设置，而不是让用户去猜为什么漏洞扫描什么都没返回
	Offline bool `json:"offline"`
	// AnalyzerOptions 是每个分析器每个键的配置值，缺席的键表示使用该分析器声明的默认值
	AnalyzerOptions map[string]map[string]string `json:"analyzerOptions,omitempty"`
	// ToolDirs 是用户额外配置的外部工具目录（来自 fizzra.yaml scan.toolDirs 或系统页运行时配置）
	ToolDirs []string `json:"toolDirs"`
	// MinScore 是质量门禁的分数下限，供面板绘制门禁线
	//
	// 暴露它不是为了在面板里重复判定逻辑，而是让门禁线跟随配置。项目页和总览页
	// 画同一个数字时读同一份来源，才不会互相矛盾
	MinScore float64 `json:"minScore"`
	// CPUCount 与扫描并发字段供系统页展示宿主机核数并支持运行时调节资源占用档位
	CPUCount                int `json:"cpuCount"`
	ScanConcurrency         int `json:"scanConcurrency"`
	HeavyConcurrency        int `json:"heavyConcurrency"`
	DefaultConcurrency      int `json:"defaultConcurrency"`
	DefaultHeavyConcurrency int `json:"defaultHeavyConcurrency"`
}

// SetConcurrency 运行时更新扫描并发与重型资源组上限，传 0 表示恢复按宿主机核数自动计算的默认值
func (s *Service) SetConcurrency(ctx context.Context, concurrency, heavyConcurrency int) (SystemInfo, error) {
	if concurrency < 0 || concurrency > 16 {
		return SystemInfo{}, fmt.Errorf("%w: concurrency must be between 0 (auto) and 16", ErrInvalid)
	}
	if heavyConcurrency < 0 || heavyConcurrency > 4 {
		return SystemInfo{}, fmt.Errorf("%w: heavyConcurrency must be between 0 (auto) and 4", ErrInvalid)
	}

	s.settingsMu.Lock()
	if err := s.saveSetting(settingKeyConcurrency, persistedConcurrency{
		Concurrency:      concurrency,
		HeavyConcurrency: heavyConcurrency,
	}); err != nil {
		s.settingsMu.Unlock()
		return SystemInfo{}, err
	}
	s.Cfg.SetConcurrency(concurrency, heavyConcurrency)
	s.settingsMu.Unlock()

	snap := s.Cfg.ScanSnapshot()
	s.Log.Info("scan concurrency changed", "concurrency", snap.Concurrency, "heavyConcurrency", snap.HeavyConcurrency)
	return s.Info(ctx), nil
}

// SetOffline 开关后续扫描的网络访问
//
// 做成运行时可改，而不只是配置文件，因为正确答案取决于机器当下的连通性，
// 为了翻一个标志重启服务器并不划算
func (s *Service) SetOffline(ctx context.Context, offline bool) error {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()

	if err := s.saveSetting(settingKeyOffline, offline); err != nil {
		return err
	}
	s.Cfg.SetOffline(offline)
	s.Log.Info("offline mode changed", "offline", offline)
	return nil
}

// SetAnalyzerOptions 替换某个分析器的设置
//
// 整份映射替换而不是合并，面板发送的是控件当前显示的内容，合并会让一个选项
// 无法被关掉，因为缺席的键会保留旧值
//
// 选项对照分析器声明的结构校验，未知的键直接拒绝。不起作用的设置比失败的设置更糟，
// 用户拨了开关却不知道它没生效
func (s *Service) SetAnalyzerOptions(ctx context.Context, analyzerName string, options map[string]string) error {
	an, err := s.analyzerByName(analyzerName)
	if err != nil {
		return err
	}

	provider, ok := an.(analyzer.OptionProvider)
	if !ok {
		return fmt.Errorf("%w: analyzer %q has no configurable options", ErrInvalid, analyzerName)
	}

	known := map[string]bool{}
	for _, opt := range provider.Options() {
		known[opt.Key] = true
	}
	for key := range options {
		if !known[key] {
			return fmt.Errorf("%w: analyzer %q has no option %q", ErrInvalid, analyzerName, key)
		}
	}

	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()

	current := s.Cfg.ScanSnapshot().AnalyzerOptions
	next := make(map[string]map[string]string, len(current)+1)
	maps.Copy(next, current)
	if len(options) == 0 {
		// 空映射表示「回到默认值」，那是条目的缺席，而不是一个装满空字符串的映射
		delete(next, analyzerName)
	} else {
		next[analyzerName] = options
	}

	if err := s.saveSetting(settingKeyAnalyzerOptions, next); err != nil {
		return err
	}
	s.Cfg.ReplaceAnalyzerOptions(next)
	s.Log.Info("analyzer options changed", "analyzer", analyzerName, "options", options)
	return nil
}

// SetToolDirs 替换全局自定义工具目录并立即重新探测全部外部工具
//
// 每个非空目录必须存在且确实是目录，避免把拼错的路径静默保存后导致无法识别
// 自动剥离 Windows「复制文件地址」自带的首尾引号，误粘贴可执行文件路径时取其所在目录
func (s *Service) SetToolDirs(ctx context.Context, dirs []string) ([]string, error) {
	cleaned := make([]string, 0, len(dirs))
	seen := make(map[string]bool, len(dirs))
	for _, raw := range dirs {
		dir := cleanPathInput(raw)
		if dir == "" {
			continue
		}
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		} else {
			dir = filepath.Clean(dir)
		}
		info, err := os.Stat(dir)
		if err != nil {
			if os.IsNotExist(err) {
				return nil, fmt.Errorf("%w: directory not found: %s", ErrInvalid, dir)
			}
			return nil, fmt.Errorf("%w: cannot access directory %s: %v", ErrInvalid, dir, err)
		}
		if !info.IsDir() {
			// 用户如果直接粘贴了某个二进制文件（如 D:\tools\gitleaks.exe），自动回落到它所在的目录
			dir = filepath.Dir(dir)
			if parentInfo, perr := os.Stat(dir); perr != nil || !parentInfo.IsDir() {
				return nil, fmt.Errorf("%w: path is not a directory: %s", ErrInvalid, raw)
			}
		}
		key := strings.ToLower(dir)
		if seen[key] {
			continue
		}
		seen[key] = true
		cleaned = append(cleaned, dir)
	}

	// 落库与改内存要串行，Reprobe 可能跑几秒，放到锁外避免拖住其它写操作
	s.settingsMu.Lock()
	err := s.saveSetting(settingKeyToolDirs, cleaned)
	if err == nil {
		s.Cfg.SetToolDirs(cleaned)
		analyzer.SetExtraToolDirs(cleaned)
	}
	s.settingsMu.Unlock()
	if err != nil {
		return nil, err
	}

	if s.Avail != nil && s.Registry != nil {
		s.Avail.Reprobe(s.Registry)
	}
	s.Log.Info("tool directories changed", "toolDirs", cleaned)
	return cleaned, nil
}

// ReprobeTools 清空工具探测缓存并重新探测全部外部工具，返回刷新后的系统信息
func (s *Service) ReprobeTools(ctx context.Context) SystemInfo {
	if s.Avail != nil && s.Registry != nil {
		s.Avail.Reprobe(s.Registry)
	}
	s.Log.Info("analyzer tools reprobed")
	return s.Info(ctx)
}

// DirEntry 描述目录浏览器中的单个子目录项
type DirEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// DirListing 是供前端目录选择器使用的只读目录列表
type DirListing struct {
	Current string     `json:"current"`
	Parent  string     `json:"parent"`
	Roots   []string   `json:"roots"`
	Entries []DirEntry `json:"entries"`
}

// ListDirs 列出指定本机目录下的子目录，供系统页「浏览目录」弹窗选择工具目录
//
// 只读目录名、不读取任何文件内容，rawPath 为空时默认从服务端当前工作目录开始
func (s *Service) ListDirs(ctx context.Context, rawPath string) (*DirListing, error) {
	target := cleanPathInput(rawPath)
	if target == "" {
		if wd, err := os.Getwd(); err == nil && wd != "" {
			target = wd
		} else if home, err := os.UserHomeDir(); err == nil && home != "" {
			target = home
		} else {
			target = "."
		}
	}
	if abs, err := filepath.Abs(target); err == nil {
		target = abs
	} else {
		target = filepath.Clean(target)
	}
	info, err := os.Stat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: directory not found: %s", ErrInvalid, target)
		}
		return nil, fmt.Errorf("%w: cannot open directory %s: %v", ErrInvalid, target, err)
	}
	if !info.IsDir() {
		target = filepath.Dir(target)
	}

	rawEntries, err := os.ReadDir(target)
	if err != nil {
		return nil, fmt.Errorf("%w: cannot read directory %s: %v", ErrInvalid, target, err)
	}

	entries := make([]DirEntry, 0, len(rawEntries))
	for _, e := range rawEntries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		lower := strings.ToLower(name)
		// 隐藏常见的 Windows 系统卷目录与 .git，保留 .tools 等工具目录可见
		if lower == "$recycle.bin" || lower == "system volume information" || lower == ".git" {
			continue
		}
		entries = append(entries, DirEntry{
			Name: name,
			Path: filepath.Join(target, name),
		})
	}

	// 把常见工具目录名（tools / _tools / .tools）排在前面，其余按字母序
	slices.SortFunc(entries, func(a, b DirEntry) int {
		ap := isPriorityToolDirName(a.Name)
		bp := isPriorityToolDirName(b.Name)
		if ap != bp {
			if ap {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})

	parent := filepath.Dir(target)
	if parent == target {
		parent = ""
	}

	return &DirListing{
		Current: target,
		Parent:  parent,
		Roots:   systemRootDirs(),
		Entries: entries,
	}, nil
}

func isPriorityToolDirName(name string) bool {
	switch strings.ToLower(name) {
	case "tools", "_tools", ".tools", "bin":
		return true
	default:
		return false
	}
}

func systemRootDirs() []string {
	if runtime.GOOS == "windows" {
		var roots []string
		for c := 'A'; c <= 'Z'; c++ {
			drive := fmt.Sprintf("%c:\\", c)
			if info, err := os.Stat(drive); err == nil && info.IsDir() {
				roots = append(roots, drive)
			}
		}
		return roots
	}
	return []string{"/"}
}

// cleanPathInput 清理用户粘贴的路径，去掉首尾空白与配对引号（如 Windows「复制文件地址」）并展开 ~
func cleanPathInput(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	if s == "" {
		return ""
	}
	if s == "~" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return home
		}
	} else if strings.HasPrefix(s, "~/") || strings.HasPrefix(s, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, s[2:])
		}
	}
	return s
}

// analyzerByName 实例化一个已注册的分析器
func (s *Service) analyzerByName(name string) (analyzer.Analyzer, error) {
	if s.Registry == nil {
		return nil, fmt.Errorf("%w: no analyzer registry", ErrInvalid)
	}
	instances, err := s.Registry.New([]string{name})
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalid, err.Error())
	}
	if len(instances) == 0 {
		return nil, fmt.Errorf("%w: analyzer %q not found", ErrInvalid, name)
	}
	return instances[0], nil
}

// Info 汇总服务器状态
func (s *Service) Info(ctx context.Context) SystemInfo {
	// 一次取快照，避免序列化途中配置被改导致响应里几个字段来自不同版本
	scan := s.Cfg.ScanSnapshot()
	toolDirs := scan.ToolDirs
	if toolDirs == nil {
		toolDirs = []string{}
	}
	workDir, _ := os.Getwd()
	info := SystemInfo{
		Version:                 Version,
		Mode:                    s.Cfg.Server.Mode,
		Database:                s.Cfg.Database.DSN,
		Workspace:               s.Cfg.Workspace.Root,
		WorkDir:                 workDir,
		ConfigFile:              s.Cfg.Source,
		Tools:                   s.Avail.Snapshot(),
		Offline:                 scan.Offline,
		AnalyzerOptions:         scan.AnalyzerOptions,
		ToolDirs:                toolDirs,
		MinScore:                s.Cfg.Quality.MinScore,
		CPUCount:                runtime.NumCPU(),
		ScanConcurrency:         scan.Concurrency,
		HeavyConcurrency:        scan.HeavyConcurrency,
		DefaultConcurrency:      config.DefaultScanConcurrency(),
		DefaultHeavyConcurrency: config.DefaultHeavyConcurrency(),
	}
	info.Analyzers = analyzer.Readiness(s.Registry, s.Avail)
	if s.Enqueuer != nil {
		info.Running = s.Enqueuer.Running()
	}
	if n, err := s.Data.Rules().Count(); err == nil {
		info.RuleCount = int(n)
	}
	if projects, err := s.Data.Projects().List(); err == nil {
		info.ProjectCount = len(projects)
	}
	return info
}

// ScanPreflight 报告一次扫描启动前用户需要知道的事
//
// 只回答一个问题：这个项目该跑的分析器里，有几个因为工具缺失跑不了
//
// 「该跑」按项目配置的所有模块语言算，并在对应模块目录下判定项目级依赖工具（如 frontend/node_modules）。
// Analyzers 是可用的那些，Blocked 是无法运行的，每项带着分析器自己声明的安装方法
func (s *Service) ScanPreflight(ctx context.Context, projectID string) (*ScanPreflight, error) {
	project, err := s.ResolveProject(ctx, projectID)
	if err != nil {
		return nil, err
	}

	lang := project.Language
	readiness := analyzer.ReadinessInModules(s.Registry, s.Avail, project.LocalPath, project.EffectiveModules())
	// 项目已固定自定义分析器集合时，预检只检查用户选中的那些，不对已取消勾选的工具弹缺失提醒
	selected := pickAnalyzers(nil, project.DefaultAnalyzers, s.Cfg.ScanSnapshot().EnabledAnalyzers)
	selectedSet := make(map[string]bool, len(selected))
	for _, name := range selected {
		selectedSet[name] = true
	}

	out := &ScanPreflight{
		Project:   project.Name,
		Language:  lang,
		Analyzers: make([]string, 0, len(readiness)),
		Blocked:   make([]BlockedAnalyzer, 0),
	}
	for _, item := range readiness {
		if len(selectedSet) > 0 && !selectedSet[item.Name] {
			continue
		}
		if item.Ready {
			out.Analyzers = append(out.Analyzers, item.Name)
			continue
		}
		// 从未探测过的不算缺失，那是接线问题，混进提醒会让用户去装一个可能已装好的工具
		if item.ProbeMissing {
			continue
		}
		out.Blocked = append(out.Blocked, BlockedAnalyzer{
			Name:         item.Name,
			Description:  item.Description,
			MissingTools: item.MissingTools,
			InstallHint:  item.InstallHint,
		})
	}
	return out, nil
}

// ScanPreflight 一次扫描的启动前检查结果
type ScanPreflight struct {
	Project  string `json:"project"`
	Language string `json:"language"`
	// Analyzers 本次会运行的分析器名字
	Analyzers []string `json:"analyzers"`
	// Blocked 是应该运行、但当前跑不了的
	Blocked []BlockedAnalyzer `json:"blocked"`
}

// BlockedAnalyzer 一个因工具缺失而无法运行的分析器
type BlockedAnalyzer struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// MissingTools 具体缺哪些可执行文件
	MissingTools []string `json:"missingTools"`
	// InstallHint 由分析器自己声明，与 MissingTools 配对给出，调用方因此不必
	// 从工具名反推命令
	InstallHint string `json:"installHint,omitempty"`
}
