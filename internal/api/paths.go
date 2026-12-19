package api

import (
	"net/http"
	"path"
	"strings"
)

// GuardPaths 在外部门面挂载时拒绝含点段、空段、反斜杠、控制字符或编码分隔符的路径。
// 外部门面经 os.Root 直接读文件；若交给 ServeMux 先清理路径，穿越路径会被重定向成合法页面
// （例如 /storefront/../index.html → /index.html 200）。
// 清理后仍属于 /api 或 /v1 的路径不拦，保留原网关的 ServeMux 清理和 /v1/v1 归一化行为。
func GuardPaths(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !gatewayPath(r.URL.Path) && !safeRequestPath(r) {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// gatewayPath 判断路径清理后是否仍落在原网关或接口前缀下。
func gatewayPath(p string) bool {
	clean := path.Clean(p)
	return clean == "/api" || strings.HasPrefix(clean, "/api/") || clean == "/v1" || strings.HasPrefix(clean, "/v1/")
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
	if strings.Contains(escaped, "%2e") || strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") || strings.Contains(escaped, "%00") {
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
