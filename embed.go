package main

import "embed"

// WebDist 内嵌前端构建产物（web/dist 由 Vite 生成）
//
//go:embed all:web/dist
var WebDist embed.FS
