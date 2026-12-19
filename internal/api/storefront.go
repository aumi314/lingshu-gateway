package api

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path"
	"regexp"
	"strings"
)

const storefrontCSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'; worker-src 'none'"

var (
	storefrontPages = map[string]string{
		"/":         "index.html",
		"/login":    "login.html",
		"/register": "register.html",
		"/terms":    "terms.html",
		"/privacy":  "privacy.html",
	}
	storefrontIcons = map[string]string{
		"/favicon.ico":          "favicon.ico",
		"/favicon.svg":          "favicon.svg",
		"/apple-touch-icon.png": "apple-touch-icon.png",
		"/favicon-16x16.png":    "favicon-16x16.png",
		"/favicon-32x32.png":    "favicon-32x32.png",
		"/favicon-48x48.png":    "favicon-48x48.png",
		"/favicon-96x96.png":    "favicon-96x96.png",
		"/favicon-192x192.png":  "favicon-192x192.png",
		"/favicon-512x512.png":  "favicon-512x512.png",
	}
	hashedAssetPattern = regexp.MustCompile(`\.[0-9a-fA-F]{8,}\.`)
)

// Storefront 挂载可信的外部静态门面。文件只读，经 os.Root 隔离，拒绝符号链接、目录和路径穿越。
type Storefront struct {
	root *os.Root
}

func OpenStorefront(dir string) (*Storefront, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &Storefront{root: root}, nil
}

func (s *Storefront) Close() error {
	if s == nil || s.root == nil {
		return nil
	}
	return s.root.Close()
}

// Handler 接管公开门面页面、站点图标和 /storefront/ 独立资源；/console 子树和 /assets 交给内置页面。
func (s *Storefront) Handler(builtin http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/console" || strings.HasPrefix(p, "/console/") || p == "/assets" || strings.HasPrefix(p, "/assets/") {
			builtin.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		if rel, ok := storefrontPages[p]; ok {
			s.serveFile(w, r, rel)
			return
		}
		if rel, ok := storefrontIcons[p]; ok {
			s.serveFile(w, r, rel)
			return
		}
		if strings.HasPrefix(p, "/storefront/") {
			rel := strings.TrimPrefix(p, "/storefront/")
			if !validStorefrontPath(rel) {
				http.NotFound(w, r)
				return
			}
			s.serveFile(w, r, "storefront/"+rel)
			return
		}
		http.NotFound(w, r)
	})
}

func validStorefrontPath(rel string) bool {
	if rel == "" || strings.HasPrefix(rel, "/") {
		return false
	}
	lower := strings.ToLower(rel)
	if strings.Contains(lower, "%2e") || strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") || strings.Contains(lower, "%00") {
		return false
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.ContainsAny(seg, "\\\x00") {
			return false
		}
		for _, r := range seg {
			if r < 0x20 || r == 0x7f {
				return false
			}
		}
	}
	return true
}

func (s *Storefront) serveFile(w http.ResponseWriter, r *http.Request, rel string) {
	f, info, err := s.openRegular(rel)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	ext := strings.ToLower(path.Ext(rel))
	if ct := storefrontContentType(ext); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
	if ext == ".html" {
		w.Header().Set("Content-Security-Policy", storefrontCSP)
		w.Header().Set("Cache-Control", "no-cache")
	} else if strings.HasPrefix(rel, "storefront/") {
		if hashedAssetPattern.MatchString(path.Base(rel)) {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
	} else {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

// openRegular 逐段检查路径，拒绝符号链接、目录和非普通文件；打开后再核对一次，避免检查后被替换。
func (s *Storefront) openRegular(rel string) (*os.File, fs.FileInfo, error) {
	info, err := s.checkRegular(rel)
	if err != nil {
		return nil, nil, err
	}
	f, err := s.root.Open(rel)
	if err != nil {
		return nil, nil, err
	}
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() {
		f.Close()
		return nil, nil, fs.ErrNotExist
	}
	after, err := s.checkRegular(rel)
	if err != nil || !os.SameFile(info, after) || !os.SameFile(after, opened) {
		f.Close()
		return nil, nil, fs.ErrNotExist
	}
	return f, opened, nil
}

func (s *Storefront) checkRegular(rel string) (fs.FileInfo, error) {
	if !validStorefrontPath(rel) {
		return nil, fs.ErrNotExist
	}
	parts := strings.Split(rel, "/")
	var info fs.FileInfo
	for i := range parts {
		current := strings.Join(parts[:i+1], "/")
		got, err := s.root.Lstat(current)
		if err != nil {
			return nil, err
		}
		if got.Mode()&fs.ModeSymlink != 0 {
			return nil, errors.New("storefront: symlink not allowed")
		}
		if i < len(parts)-1 {
			if !got.IsDir() {
				return nil, fs.ErrNotExist
			}
		} else {
			if !got.Mode().IsRegular() {
				return nil, fs.ErrNotExist
			}
			info = got
		}
	}
	if info == nil {
		return nil, fs.ErrNotExist
	}
	return info, nil
}

func storefrontContentType(ext string) string {
	switch ext {
	case ".html":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".json":
		return "application/json"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".ico":
		return "image/x-icon"
	case ".webp":
		return "image/webp"
	case ".woff2":
		return "font/woff2"
	case ".woff":
		return "font/woff"
	case ".txt":
		return "text/plain; charset=utf-8"
	case ".xml":
		return "application/xml"
	}
	return ""
}
