//go:build !noweb

// Package web 把构建好的前端嵌进二进制
//
// dist 目录由 frontend/ 下的 `npm run build` 生成，是可选的。未构建时 Dist 返回 nil，
// 服务端改为返回说明如何构建的页面，没有 Node.js 的全新克隆里 `go build` 仍然可用，
// 命令行和 CI 都依赖这一点
package web

import (
	"embed"
	"io/fs"
)

// 仪表盘的构建挂在 `go generate` 后面
//
// `go:embed` 在编译时给文件拍快照，前端必须先于 Go 构建完成，顺序搞错会静默嵌进
// 一个空目录。脚本自动按环境分流：本地开发跳过未变更的 `npm ci` 并仅跑 `vite build`
// （约 1–2 秒），同时保底补回 dist/.gitkeep；CI（`CI=true`）或显式设置
// `FIZZRA_EMBED_VERIFY=1` 时自动执行完整类型检查与全量冒烟/渲染/主题/双语验收
//
//	go generate ./backend/internal/web/...   # 本地快编前端
//	go build ./backend/cmd/fizzra            # 嵌入并编译单二进制
//
//go:generate node ../../../frontend/scripts/build-embed.mjs

// all: 前缀不能省，Vite 会在以 "_" 或 "." 开头的目录下产出资源，没有这个前缀这些文件会被漏掉
//
//go:embed all:dist
var embedded embed.FS

// Dist 返回前端文件系统，仪表盘未构建时为 nil
func Dist() fs.FS {
	sub, err := fs.Sub(embedded, "dist")
	if err != nil {
		return nil
	}
	// 没有 index.html 的构建产物不是可用的仪表盘
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return nil
	}
	return sub
}
