package analyzer

import (
	"cmp"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rolingg/fizzra/backend/internal/model"
)

// strongManifest 定义按优先级排列的语言清单信号
type strongManifest struct {
	names    []string
	language string
	kind     string
}

// strongManifests 按优先级列出框架与语言构建清单
//
// 框架标记排在最前；pom.xml / go.mod / Cargo.toml / composer.json 排在 package.json 之前，
// 因为带前端构建脚本的后端仓库根目录往往两者都有，根目录本身仍按后端语言归类，
// 而真正的前端代码在独立子目录（如 frontend/）会被识别为单独模块
var strongManifests = []strongManifest{
	{names: []string{"wails.json"}, language: model.LanguageGo, kind: model.ProjectKindWails},
	{names: []string{"tauri.conf.json"}, language: model.LanguageRust},
	{names: []string{"go.mod"}, language: model.LanguageGo},
	{names: []string{"Cargo.toml"}, language: model.LanguageRust},
	{names: []string{"pyproject.toml", "setup.py", "requirements.txt"}, language: model.LanguagePython},
	{names: []string{"pom.xml", "build.gradle", "build.gradle.kts"}, language: model.LanguageJava},
	{names: []string{".sln", ".csproj"}, language: model.LanguageCSharp},
	{names: []string{"composer.json"}, language: model.LanguagePHP},
	{names: []string{"CMakeLists.txt", "meson.build", "compile_commands.json"}, language: model.LanguageCpp},
	{names: []string{"package.json", "tsconfig.json"}, language: model.LanguageJavaScript},
}

// weakManifests 仅在整棵目录无任何强清单时按源码扩展名兜底识别
var weakManifests = []strongManifest{
	{names: []string{".c", ".cc", ".cpp", ".cxx"}, language: model.LanguageCpp},
	{names: []string{".php"}, language: model.LanguagePHP},
}

// DetectProjectModules 自动识别仓库的语言、框架与多模块布局
//
// 识别策略：
//   - 遵守仓库根目录 .gitignore 与常见构建/依赖跳过目录，避免把 demo/docs/node_modules 误报为模块
//   - 若根目录存在强清单（如 go.mod），保留根目录模块，同时发现一级子目录中的其他语言强清单模块（如 frontend/）
//   - 若根目录无强清单（典型 Monorepo），扫描一级与二级子目录（如 backend/、frontend/、apps/api、apps/web）
//   - 若全部目录都无强清单，则按扩展名弱信号兜底；仍无命中时回退到默认 Go，与旧 CLI 行为兼容
func DetectProjectModules(dir string) (primaryLang, primaryKind string, modules []model.ProjectModule) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return model.LanguageGo, "", nil
	}
	info, err := os.Stat(absDir)
	if err != nil || !info.IsDir() {
		return model.LanguageGo, "", nil
	}

	ignore := &FileSet{root: absDir, ignores: readGitignore(absDir, "")}
	rootLang, rootKind, rootStrong := detectDirStrong(absDir, ignore, "")
	if rootStrong {
		modules = append(modules, model.ProjectModule{Path: ".", Language: rootLang, Kind: rootKind})
	}

	entries, readErr := os.ReadDir(absDir)
	if readErr == nil {
		modules = append(modules, detectStrongSubdirModules(absDir, entries, ignore, rootStrong, rootLang)...)
	}
	if len(modules) == 0 {
		modules = detectWeakFallbackModules(absDir, entries, readErr, ignore)
	}
	if len(modules) == 0 {
		return model.LanguageGo, "", nil
	}

	sortDetectedModules(modules)
	primaryLang, primaryKind = pickPrimaryModule(absDir, modules)
	return primaryLang, primaryKind, modules
}

func detectStrongSubdirModules(absDir string, entries []os.DirEntry, ignore *FileSet, rootStrong bool, rootLang string) []model.ProjectModule {
	var modules []model.ProjectModule
	for _, e := range entries {
		if !e.IsDir() || skipModuleDetectDir(e.Name()) || ignore.matchesIgnoreRules(e.Name(), true) {
			continue
		}
		rel := e.Name()
		subAbs := filepath.Join(absDir, rel)
		subIgnore := extendIgnoreSet(ignore, subAbs, rel)

		if lang, kind, ok := detectDirStrong(subAbs, subIgnore, rel); ok {
			if rootStrong && lang == rootLang {
				continue
			}
			modules = append(modules, model.ProjectModule{Path: rel, Language: lang, Kind: kind})
			continue
		}
		if !rootStrong {
			modules = append(modules, detectLevel2Modules(subAbs, rel, subIgnore)...)
		}
	}
	return modules
}

func detectWeakFallbackModules(absDir string, entries []os.DirEntry, readErr error, ignore *FileSet) []model.ProjectModule {
	if weakLang, ok := detectDirWeak(absDir, ignore, ""); ok {
		return []model.ProjectModule{{Path: ".", Language: weakLang}}
	}
	if readErr != nil {
		return nil
	}
	var modules []model.ProjectModule
	for _, e := range entries {
		if !e.IsDir() || skipModuleDetectDir(e.Name()) || ignore.matchesIgnoreRules(e.Name(), true) {
			continue
		}
		rel := e.Name()
		subAbs := filepath.Join(absDir, rel)
		subIgnore := extendIgnoreSet(ignore, subAbs, rel)
		if weakLang, ok := detectDirWeak(subAbs, subIgnore, rel); ok {
			modules = append(modules, model.ProjectModule{Path: rel, Language: weakLang})
		}
	}
	return modules
}

// detectLevel2Modules 扫描一级容器目录下的直接子目录（二级深度）寻找强清单
func detectLevel2Modules(parentAbs, parentRel string, ignore *FileSet) []model.ProjectModule {
	entries, err := os.ReadDir(parentAbs)
	if err != nil {
		return nil
	}
	var found []model.ProjectModule
	for _, e := range entries {
		if !e.IsDir() || skipModuleDetectDir(e.Name()) {
			continue
		}
		rel := path.Join(parentRel, e.Name())
		if ignore.matchesIgnoreRules(rel, true) {
			continue
		}
		subAbs := filepath.Join(parentAbs, e.Name())
		subIgnore := extendIgnoreSet(ignore, subAbs, rel)
		if lang, kind, ok := detectDirStrong(subAbs, subIgnore, rel); ok {
			found = append(found, model.ProjectModule{
				Path:     rel,
				Language: lang,
				Kind:     kind,
			})
		}
	}
	return found
}

// detectDirStrong 检查单个目录中是否存在强清单信号，忽略被 .gitignore 排除的文件
func detectDirStrong(dir string, ignore *FileSet, relPrefix string) (string, string, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", "", false
	}
	fileNames := make(map[string]bool, len(entries))
	var exts []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		relFile := e.Name()
		if relPrefix != "" {
			relFile = path.Join(relPrefix, e.Name())
		}
		if ignore != nil && ignore.matchesIgnoreRules(relFile, false) {
			continue
		}
		fileNames[e.Name()] = true
		if ext := strings.ToLower(filepath.Ext(e.Name())); ext != "" {
			exts = append(exts, ext)
		}
	}

	for _, m := range strongManifests {
		for _, name := range m.names {
			if strings.HasPrefix(name, ".") {
				if slices.Contains(exts, strings.ToLower(name)) {
					return m.language, m.kind, true
				}
				continue
			}
			if fileNames[name] {
				return m.language, m.kind, true
			}
		}
	}
	return "", "", false
}

// detectDirWeak 检查单个目录中是否存在弱扩展名信号（用于无构建清单的 C/C++ 或 PHP 目录）
func detectDirWeak(dir string, ignore *FileSet, relPrefix string) (string, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}
	var exts []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		relFile := e.Name()
		if relPrefix != "" {
			relFile = path.Join(relPrefix, e.Name())
		}
		if ignore != nil && ignore.matchesIgnoreRules(relFile, false) {
			continue
		}
		if ext := strings.ToLower(filepath.Ext(e.Name())); ext != "" {
			exts = append(exts, ext)
		}
	}

	for _, m := range weakManifests {
		for _, ext := range m.names {
			if slices.Contains(exts, strings.ToLower(ext)) {
				return m.language, true
			}
		}
	}
	return "", false
}

// extendIgnoreSet 派生包含子目录局部 .gitignore 的浅拷贝检查器，不污染父目录规则
func extendIgnoreSet(parent *FileSet, subAbs, subRel string) *FileSet {
	nested := readGitignore(subAbs, subRel)
	if len(nested) == 0 {
		return parent
	}
	combined := make([]ignoreRule, 0, len(parent.ignores)+len(nested))
	combined = append(combined, parent.ignores...)
	combined = append(combined, nested...)
	return &FileSet{
		root:    parent.root,
		ignores: combined,
	}
}

// sortDetectedModules 将根目录 "." 置顶，其余模块按路径字典序排列，确保结果确定
func sortDetectedModules(modules []model.ProjectModule) {
	slices.SortStableFunc(modules, func(a, b model.ProjectModule) int {
		aRoot := a.Path == "."
		bRoot := b.Path == "."
		if aRoot != bRoot {
			if aRoot {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Path, b.Path)
	})
}

// pickPrimaryModule 从识别出的模块中选出项目的主语言与主框架
func pickPrimaryModule(absDir string, modules []model.ProjectModule) (string, string) {
	// Tauri 仓库根目录通常是前端 package.json，核心后端在 src-tauri/，保持主语言为 Rust
	if _, err := os.Stat(filepath.Join(absDir, "src-tauri", "tauri.conf.json")); err == nil {
		for _, m := range modules {
			if m.Language == model.LanguageRust {
				return m.Language, m.Kind
			}
		}
	}
	// Wails 或其他根模块优先作为主语言
	for _, m := range modules {
		if m.Path == "." {
			return m.Language, m.Kind
		}
	}
	// 无根模块时，优先选后端语言（非 JS/TS）作主语言，便于与后端优先习惯对齐
	for _, m := range modules {
		if m.Language != model.LanguageJavaScript {
			return m.Language, m.Kind
		}
	}
	return modules[0].Language, modules[0].Kind
}

// skipModuleDetectDir 列出自动模块识别应跳过的非源码目录
func skipModuleDetectDir(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	switch name {
	case "node_modules", "vendor", "target", "dist", "build", "bin", "tmp",
		"venv", "coverage", "testdata", "_tools", "__pycache__":
		return true
	}
	return false
}
