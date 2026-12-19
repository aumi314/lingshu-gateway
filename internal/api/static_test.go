package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/aumi314/lingshu/internal/config"
	"github.com/aumi314/lingshu/internal/relay"
)

func testWeb() fstest.MapFS {
	return fstest.MapFS{
		"index.html":    {Data: []byte(`<!doctype html><html><head><link rel="icon" type="image/svg+xml" href="/assets/logo.svg" /><link rel="apple-touch-icon" href="/assets/apple.png" /><meta name="theme-color" content="#0b0d12" /><title>灵枢 Lingshu</title></head><body>console</body></html>`)},
		"assets/app.js": {Data: []byte("console.log(1)")},
	}
}

func TestStaticSiteInjection(t *testing.T) {
	site := config.Site{Name: "示例站", EnglishName: "Example", MailFromName: "示例邮件", PrimaryColor: "#12AB34", LogoURL: "/storefront/logo.svg"}
	h := Static(testWeb(), site, false)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/console", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<title>示例站 Example</title>") {
		t.Fatalf("title not injected: %s", body)
	}
	if got := strings.Count(body, `href="/storefront/logo.svg"`); got != 2 {
		t.Fatalf("icon links replaced %d times, want 2: %s", got, body)
	}
	if !strings.Contains(body, `<meta name="theme-color" content="#0b0d12" />`) {
		t.Fatalf("theme-color changed unexpectedly: %s", body)
	}
	if rec.Header().Get("Cache-Control") != "no-cache" || rec.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("headers = %v", rec.Header())
	}
	var public map[string]any
	m := regexp.MustCompile(`<script id="lingshu-site-config" type="application/json">(.*?)</script>`).FindStringSubmatch(body)
	if len(m) != 2 {
		t.Fatalf("site config missing: %s", body)
	}
	if err := json.Unmarshal([]byte(m[1]), &public); err != nil {
		t.Fatal(err)
	}
	if len(public) != 4 || public["site_name"] != "示例站" || public["site_english_name"] != "Example" || public["primary_color"] != "#12ab34" || public["logo_url"] != "/storefront/logo.svg" {
		t.Fatalf("public config = %v", public)
	}
	if !strings.Contains(body, `<script id="lingshu-runtime" type="application/json">{"external_storefront":false}</script>`) {
		t.Fatalf("runtime marker missing: %s", body)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/console", nil))
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Fatalf("HEAD /console = %d body %q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("asset = %d %v", rec.Code, rec.Header())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/missing.js", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("POST / = %d", rec.Code)
	}
}

func TestStaticEscapesScriptInjection(t *testing.T) {
	site := config.Site{Name: `</script><script>alert(1)</script>`, EnglishName: "X"}
	h := Static(testWeb(), site, true)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/console", nil))
	body := rec.Body.String()
	if strings.Contains(body, `</script><script>alert(1)`) {
		t.Fatalf("closing script tag leaked: %s", body)
	}
	if !strings.Contains(body, `\u003c/script\u003e`) {
		t.Fatalf("expected escaped site name in JSON: %s", body)
	}
	if !strings.Contains(body, `"external_storefront":true`) {
		t.Fatalf("external runtime marker missing: %s", body)
	}
}

func TestGuardPaths(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok:" + r.URL.Path))
	})
	h := GuardPaths(mux)
	allowed := []string{"/", "/console", "/console/wallet?order=1#frag", "/console/", "/api/me", "/storefront/app.1a2b3c4d5e.js", "/v1/messages", "/v1/v1/messages"}
	for _, p := range allowed {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://example.test"+p, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s rejected: %d %q", p, rec.Code, rec.Body.String())
		}
	}
	// 原网关和接口路径保留 ServeMux 的归一化重定向，不再被门面守卫拦成 404。
	for _, p := range []string{"/v1//messages", "/v1/./messages", "/api//me", "//v1/messages"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://example.test"+p, nil))
		if rec.Code != http.StatusTemporaryRedirect {
			t.Errorf("%s should keep ServeMux redirect, got %d %q", p, rec.Code, rec.Body.String())
		}
	}
	rejected := []string{
		"/storefront/../secret",
		"/storefront/./secret",
		"/storefront//secret",
		"/storefront/%2e%2e/secret",
		"/storefront/%2E%2E/secret",
		"/storefront/%2fsecret",
		"/storefront/%5csecret",
		"/storefront/a%00b",
		"/console/..%2fadmin",
		"/api/../secret",
		"/api/%2e%2e/secret",
		"/v1/../secret",
	}
	for _, p := range rejected {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://example.test"+p, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s should be 404, got %d %q", p, rec.Code, rec.Body.String())
		}
	}

	// 与真实服务相同的组合：先合并 /v1/v1，再交给 ServeMux；门面守卫不能破坏网关归一化。
	relayMux := http.NewServeMux()
	relayMux.HandleFunc("POST /v1/messages", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("messages")) })
	combined := GuardPaths(relay.CollapseDoubleV1(relayMux))
	rec := httptest.NewRecorder()
	combined.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "http://example.test/v1/v1/messages", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "messages" {
		t.Fatalf("POST /v1/v1/messages = %d %q", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	combined.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "http://example.test/v1//messages", nil))
	if rec.Code != http.StatusTemporaryRedirect || rec.Header().Get("Location") != "/v1/messages" {
		t.Fatalf("POST /v1//messages = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	rec = httptest.NewRecorder()
	combined.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://example.test/storefront/../index.html", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("storefront traversal = %d", rec.Code)
	}
}

func TestStorefrontRoutesAndIsolation(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	pages := map[string]string{
		"index.html":    "page:index",
		"login.html":    "page:login",
		"register.html": "page:register",
		"terms.html":    "page:terms",
		"privacy.html":  "page:privacy",
	}
	for name, marker := range pages {
		content := `<!doctype html><html><head><title>示例站 Example</title></head><body>` + marker + `</body></html>`
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	icons := []string{"favicon.ico", "favicon.svg", "apple-touch-icon.png", "favicon-16x16.png", "favicon-32x32.png", "favicon-48x48.png", "favicon-96x96.png", "favicon-192x192.png", "favicon-512x512.png"}
	for _, name := range icons {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("icon:"+name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "storefront", "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"app.1a2b3c4d5e.js": "console.log(1)",
		"styles.css":        "body{}",
		"logo.svg":          "<svg></svg>",
	} {
		if err := os.WriteFile(filepath.Join(dir, "storefront", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(dir, "storefront", "leak.js")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "storefront", "escape")); err != nil {
		t.Fatal(err)
	}

	storefront, err := OpenStorefront(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer storefront.Close()
	site := config.Site{Name: "示例站", EnglishName: "Example", PrimaryColor: "#123456", LogoURL: "/storefront/logo.svg"}
	builtin := Static(testWeb(), site, true)
	mux := http.NewServeMux()
	mux.Handle("/", storefront.Handler(builtin))
	srv := httptest.NewServer(GuardPaths(mux))
	defer srv.Close()

	get := func(path string) (*http.Response, string) {
		t.Helper()
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp, string(body)
	}

	for path, marker := range map[string]string{
		"/":         "page:index",
		"/login":    "page:login",
		"/register": "page:register",
		"/terms":    "page:terms",
		"/privacy":  "page:privacy",
	} {
		resp, body := get(path)
		if resp.StatusCode != 200 || !strings.Contains(body, marker) {
			t.Fatalf("%s = %d %q", path, resp.StatusCode, body)
		}
		if resp.Header.Get("Cache-Control") != "no-cache" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("%s headers = %v", path, resp.Header)
		}
		csp := resp.Header.Get("Content-Security-Policy")
		for _, want := range []string{"script-src 'self'", "worker-src 'none'", "frame-ancestors 'none'", "object-src 'none'"} {
			if !strings.Contains(csp, want) {
				t.Fatalf("%s CSP missing %q: %s", path, want, csp)
			}
		}
	}

	for _, icon := range icons {
		resp, body := get("/" + icon)
		if resp.StatusCode != 200 || body != "icon:"+icon {
			t.Fatalf("icon %s = %d %q", icon, resp.StatusCode, body)
		}
		if resp.Header.Get("Content-Type") == "" {
			t.Fatalf("icon %s missing content type", icon)
		}
	}

	resp, body := get("/storefront/app.1a2b3c4d5e.js")
	if resp.StatusCode != 200 || body != "console.log(1)" || !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/javascript") {
		t.Fatalf("hashed asset = %d %q %v", resp.StatusCode, body, resp.Header)
	}
	resp, _ = get("/storefront/styles.css")
	if resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "no-cache" || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/css") {
		t.Fatalf("unhashed asset = %d %v", resp.StatusCode, resp.Header)
	}
	resp, _ = get("/storefront/logo.svg")
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("logo = %d %v", resp.StatusCode, resp.Header)
	}

	resp, body = get("/console/wallet?order=abc")
	if resp.StatusCode != 200 || !strings.Contains(body, "<title>示例站 Example</title>") || !strings.Contains(body, `"external_storefront":true`) || !strings.Contains(body, "<body>console</body>") {
		t.Fatalf("console = %d %q", resp.StatusCode, body)
	}
	resp, _ = get("/assets/app.js")
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("built-in asset = %d %v", resp.StatusCode, resp.Header)
	}
	resp, _ = get("/assets/missing.js")
	if resp.StatusCode != 404 {
		t.Fatalf("missing built-in asset = %d", resp.StatusCode)
	}
	resp, body = get("/assets")
	if resp.StatusCode != 200 || !strings.Contains(body, "<body>console</body>") {
		t.Fatalf("exact /assets should use built-in page: %d %q", resp.StatusCode, body)
	}

	for _, path := range []string{
		"/storefront/missing.js",
		"/storefront/",
		"/storefront/dir",
		"/storefront/dir/",
		"/nope",
		"/keys",
		"/login/",
		"/storefront/leak.js",
		"/storefront/escape/secret.txt",
		"/storefront/%2e%2e/index.html",
		"/storefront/../index.html",
		"/storefront/%2fetc%2fpasswd",
		"/storefront/app.1a2b3c4d5e.js/",
	} {
		resp, _ := get(path)
		if resp.StatusCode != 404 {
			t.Errorf("%s should be 404, got %d", path, resp.StatusCode)
		}
	}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/login", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("POST /login = %d", resp.StatusCode)
	}
}

func TestOpenStorefrontMissingDir(t *testing.T) {
	if _, err := OpenStorefront(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected error for missing storefront directory")
	}
}
