// Package webui 将 Next.js 静态导出产物（output: export）embed 进二进制，
// 使单二进制同端口提供控制台 UI + API + Open API（EASM 式一体化部署）。
// dist 目录由 deploy/binary/build.sh 在编译前填充；仓库内仅保留 .gitkeep 占位。
package webui

import (
	"embed"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var distFS embed.FS

// Handler 静态文件服务 + App Router export 路由回退：
// /login → login.html；/assets/findings → assets/findings.html；未知路径回退 index.html。
func Handler() http.Handler {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upath := path.Clean("/" + r.URL.Path)
		rel := strings.TrimPrefix(upath, "/")
		if rel != "" {
			if st, err := fs.Stat(sub, rel); err == nil && !st.IsDir() {
				fileServer.ServeHTTP(w, r)
				return
			}
			for _, cand := range []string{rel + ".html", rel + "/index.html"} {
				if _, err := fs.Stat(sub, cand); err == nil {
					r2 := r.Clone(r.Context())
					r2.URL.Path = "/" + cand
					fileServer.ServeHTTP(w, r2)
					return
				}
			}
		}
		// 根路径与未知路径：直接输出 index.html 内容（避免 FileServer 对 /index.html 的规范化 301 循环）
		f, err := sub.Open("index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, "index.html", st.ModTime(), f.(io.ReadSeeker))
	})
}
