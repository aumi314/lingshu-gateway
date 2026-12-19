package api

import (
	"encoding/json"
	"html"
	"io/fs"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/aumi314/lingshu/internal/config"
)

var (
	htmlTitlePattern = regexp.MustCompile(`(?is)<title>.*?</title>`)
	htmlLinkPattern  = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	htmlHrefPattern  = regexp.MustCompile(`(?i)\bhref="[^"]*"`)
	htmlHeadEnd      = regexp.MustCompile(`(?is)</head\s*>`)
)

// Static 提供嵌入的前端页面。带哈希的 assets 长期缓存；其余路径返回 index.html（前端路由），且不缓存。
// site 来自部署环境，external 表示公开页面是否已由外部门面接管（内置页面只服务 /console 子树）。
func Static(dist fs.FS, site config.Site, external bool) http.Handler {
	var files http.Handler
	var index []byte
	if dist != nil {
		files = http.FileServerFS(dist)
		index, _ = fs.ReadFile(dist, "index.html")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/")
		if strings.HasPrefix(path, "assets/") {
			if dist == nil {
				http.NotFound(w, r)
				return
			}
			if info, err := fs.Stat(dist, path); err == nil && info.Mode().IsRegular() {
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
		body := injectSiteHTML(index, site, external)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Write(body)
	})
}

// injectSiteHTML 在返回内置 index.html 时直出站点标题、公开配置和运行模式，避免首屏闪烁。
func injectSiteHTML(index []byte, site config.Site, external bool) []byte {
	site = site.Normalized()
	out := htmlTitlePattern.ReplaceAll(index, []byte("<title>"+html.EscapeString(site.DisplayTitle())+"</title>"))
	if site.LogoURL != "" {
		out = replaceIconLinks(out, site.LogoURL)
	}
	public, err := json.Marshal(site.Public())
	if err == nil {
		out = injectHeadTag(out, `<script id="lingshu-site-config" type="application/json">`+safeJSONForScript(public)+`</script>`)
	}
	runtime, _ := json.Marshal(struct {
		ExternalStorefront bool `json:"external_storefront"`
	}{ExternalStorefront: external})
	out = injectHeadTag(out, `<script id="lingshu-runtime" type="application/json">`+safeJSONForScript(runtime)+`</script>`)
	return out
}

func replaceIconLinks(doc []byte, logoURL string) []byte {
	escaped := html.EscapeString(logoURL)
	return htmlLinkPattern.ReplaceAllFunc(doc, func(tag []byte) []byte {
		lower := strings.ToLower(string(tag))
		if !strings.Contains(lower, `rel="icon"`) && !strings.Contains(lower, `rel="apple-touch-icon"`) && !strings.Contains(lower, `rel="shortcut icon"`) {
			return tag
		}
		return htmlHrefPattern.ReplaceAll(tag, []byte(`href="`+escaped+`"`))
	})
}

func injectHeadTag(doc []byte, tag string) []byte {
	if loc := htmlHeadEnd.FindIndex(doc); loc != nil {
		res := make([]byte, 0, len(doc)+len(tag)+1)
		res = append(res, doc[:loc[0]]...)
		res = append(res, tag...)
		res = append(res, '\n')
		res = append(res, doc[loc[0]:]...)
		return res
	}
	return append(doc, []byte(tag)...)
}

// safeJSONForScript 防止 JSON 内容闭合 script 标签或打断 JavaScript 解析。
func safeJSONForScript(raw []byte) string {
	s := string(raw)
	s = strings.ReplaceAll(s, "<", `\u003c`)
	s = strings.ReplaceAll(s, ">", `\u003e`)
	s = strings.ReplaceAll(s, "&", `\u0026`)
	s = strings.ReplaceAll(s, "\u2028", `\u2028`)
	s = strings.ReplaceAll(s, "\u2029", `\u2029`)
	return s
}
