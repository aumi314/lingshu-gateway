package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/aumi314/lingshu/internal/store"
)

func TestValidateBranding(t *testing.T) {
	b, err := store.ValidateBranding(store.Branding{
		SiteName:        "问渠\r\n",
		SiteEnglishName: "Wenqu",
		Preset:          store.BrandingPresetAcademicSplit,
		LoginSlogan:     "问渠那得清如许\r\n为有源头活水来\n",
	})
	if err != nil {
		t.Fatalf("ValidateBranding: %v", err)
	}
	if b.SiteName != "问渠" {
		t.Fatalf("site_name = %q, want 问渠", b.SiteName)
	}
	if b.LogoStyle != store.LogoStyleWenqu {
		t.Fatalf("logo_style = %q, want wenqu", b.LogoStyle)
	}
	if b.LoginSlogan != "问渠那得清如许\n为有源头活水来" {
		t.Fatalf("login_slogan = %q", b.LoginSlogan)
	}
	if _, err := store.ValidateBranding(store.Branding{Preset: "unknown"}); err == nil {
		t.Fatal("expected error for unknown preset")
	}
	if _, err := store.ValidateBranding(store.Branding{SiteName: strings.Repeat("a", 41)}); err == nil {
		t.Fatal("expected error for oversized site_name")
	}
}

func TestStaticWithBrandingInjection(t *testing.T) {
	fs := fstest.MapFS{
		"index.html": {Data: []byte(`<!doctype html><html><head><meta name="theme-color" content="#0b0d12" /><title>灵枢 Lingshu</title></head><body><div id="root"></div></body></html>`)},
	}
	h := StaticWithBranding(fs, func(context.Context) store.Branding {
		return store.Branding{
			SiteName:        "问渠",
			SiteEnglishName: "Wenqu",
			Preset:          store.BrandingPresetAcademicSplit,
			LogoStyle:       store.LogoStyleWenqu,
			LoginSubtitle:   `</script><script>alert(1)</script>`,
		}
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/login", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<title>问渠 Wenqu</title>") {
		t.Fatalf("title not replaced: %s", body)
	}
	if !strings.Contains(body, `content="#185f63"`) {
		t.Fatalf("theme-color not updated for academic-split: %s", body)
	}
	if !strings.Contains(body, `<script id="lingshu-site-config" type="application/json">`) {
		t.Fatalf("site config script missing: %s", body)
	}
	if strings.Contains(body, `</script><script>alert(1)`) {
		t.Fatalf("unescaped closing script tag leaked: %s", body)
	}
}
