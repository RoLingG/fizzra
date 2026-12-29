//go:build noweb

// Package web 在 noweb 构建标签下不嵌入任何前端静态资源，
// 减小供 CI、纯命令行与 MCP 场景使用的二进制体积
package web

import "io/fs"

// Dist 在 noweb 构建下始终返回 nil
// API、命令行与 MCP 能力不受影响
func Dist() fs.FS {
	return nil
}
