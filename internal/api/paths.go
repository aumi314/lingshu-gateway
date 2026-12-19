package api

import (
	"net/http"
	"strings"
)

// GuardPaths 在进入 ServeMux 之前拒绝含点段、空段、反斜杠、控制字符或编码分隔符的路径。
// 否则 ServeMux 会先把路径清理成别的地址再重定向，既掩盖了穿越尝试，也可能让未知路径绕过 404。
func GuardPaths(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !safeRequestPath(r) {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func safeRequestPath(r *http.Request) bool {
	p := r.URL.Path
	if p == "" {
		return false
	}
	for _, ch := range p {
		if ch < 0x20 || ch == 0x7f || ch == '\\' {
			return false
		}
	}
	escaped := strings.ToLower(r.URL.EscapedPath())
	if strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") || strings.Contains(escaped, "%00") {
		return false
	}
	if p == "/" {
		return true
	}
	if strings.HasPrefix(p, "//") {
		return false
	}
	trimmed := strings.TrimSuffix(p, "/")
	if trimmed == "" {
		return false
	}
	for _, seg := range strings.Split(strings.TrimPrefix(trimmed, "/"), "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}
