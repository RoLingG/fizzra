package analyzer

import (
	"os"
	"path/filepath"
)

// readFileInDir 在 dir 目录边界内读取相对路径 rel，利用 os.Root 防止路径穿越与符号链接逃逸
func readFileInDir(dir, rel string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return root.ReadFile(filepath.FromSlash(rel))
}

// openFileInDir 在 dir 目录边界内以只读方式打开相对路径 rel
func openFileInDir(dir, rel string) (*os.File, error) {
	return os.OpenInRoot(dir, filepath.FromSlash(rel))
}

// openResolvedFile 解析目标文件的真实父目录并在该目录边界内只读打开文件
func openResolvedFile(path string) (*os.File, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	realPath, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	return os.OpenInRoot(filepath.Dir(realPath), filepath.Base(realPath))
}
