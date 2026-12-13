package api

import (
	"bytes"
	"context"
	"encoding/json"
	"html"
	"io/fs"
	"net/http"
	"regexp"
	"strings"

	"github.com/aumi314/lingshu/internal/store"
)

var (
	htmlTitlePattern      = regexp.MustCompile(`(?is)<title>.*?</title>`)
	htmlThemeColorPattern = regexp.MustCompile(`(?i)<meta\s+name="theme-color"\s+content="[^"]*"\s*/?>`)
)

// Static 提供嵌入的前端页面。带哈希的 assets 长期缓存；其余路径都返回 index.html（前端路由），且不缓存。
func Static(dist fs.FS) http.Handler {
	return StaticWithBranding(dist, nil)
}

// StaticWithBranding 在返回 index.html 时直出当前站点标题与白名单品牌配置，避免首屏闪烁。
func StaticWithBranding(dist fs.FS, branding func(context.Context) store.Branding) http.Handler {
	files := http.FileServerFS(dist)
	index, _ := fs.ReadFile(dist, "index.html")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/")
		if strings.HasPrefix(path, "assets/") {
			if _, err := fs.Stat(dist, path); err == nil {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				files.ServeHTTP(w, r)
				return
			}
			http.NotFound(w, r)
			return
		}
		if index == nil {
			http.Error(w, "前端还没有构建，请先运行 make build", http.StatusNotFound)
			return
		}
		body := index
		if branding != nil {
			body = injectBrandingHTML(index, branding(r.Context()))
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(body)
	})
}

func injectBrandingHTML(index []byte, b store.Branding) []byte {
	out := htmlTitlePattern.ReplaceAll(index, []byte("<title>"+html.EscapeString(b.DisplayTitle())+"</title>"))
	if b.Preset == store.BrandingPresetAcademicSplit {
		out = htmlThemeColorPattern.ReplaceAll(out, []byte(`<meta name="theme-color" content="#185f63" />`))
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return out
	}
	// 防止 JSON 内容闭合 script 标签，同时 type="application/json" 不触发可执行脚本，兼容严格 CSP。
	safe := strings.ReplaceAll(string(raw), "<", `\u003c`)
	tag := []byte(`<script id="lingshu-site-config" type="application/json">` + safe + `</script>`)
	if i := bytes.Index(bytes.ToLower(out), []byte("</head>")); i >= 0 {
		res := make([]byte, 0, len(out)+len(tag)+1)
		res = append(res, out[:i]...)
		res = append(res, tag...)
		res = append(res, '\n')
		res = append(res, out[i:]...)
		return res
	}
	return out
}
