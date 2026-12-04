package main

import (
	"embed"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// 数据库与 downloads 目录固定在可执行文件旁边，双击启动不会因 CWD 漂移而丢数据
	baseDir := exeDir()
	app := NewApp(baseDir)

	err := wails.Run(&options.App{
		Title:  "NovaForge 星芒锻图",
		Width:  1280,
		Height: 860,
		AssetServer: &assetserver.Options{
			Assets: assets,
			// 嵌入资源没命中的请求落到这里：把 /downloads/<file> 映射到本地图片目录，
			// 前端 <img src="/downloads/1_3.png"> 即可渲染，无需逐张 base64 传输。
			Handler: http.HandlerFunc(app.serveDownloads),
		},
		BackgroundColour: &options.RGBA{R: 18, G: 18, B: 24, A: 1},
		OnStartup:        app.startup,
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}

func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

// serveDownloads 只放行 /downloads/ 前缀，其余一律 404。
// 用 filepath.Base 防目录穿越。
func (a *App) serveDownloads(rw http.ResponseWriter, req *http.Request) {
	if !strings.HasPrefix(req.URL.Path, "/downloads/") {
		http.NotFound(rw, req)
		return
	}
	name := filepath.Base(req.URL.Path)
	f, err := os.Open(filepath.Join(a.baseDir, "downloads", name))
	if err != nil {
		http.NotFound(rw, req)
		return
	}
	defer f.Close()
	http.ServeContent(rw, req, name, time.Time{}, f)
}
