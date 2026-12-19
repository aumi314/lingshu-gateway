package config

import (
	"strings"
	"testing"
)

func TestExplicitPaymentPublicURL(t *testing.T) {
	t.Setenv("LINGSHU_DATABASE_URL", "postgres://local/test")
	for _, u := range []string{"", "https://gateway.example/", "http://localhost:8300"} {
		t.Setenv("LINGSHU_PUBLIC_URL", u)
		if _, err := Load(); err != nil {
			t.Fatal(u, err)
		}
	}
	for _, u := range []string{"http://public.example", "https://secret@example.com", "https://example.com?host=evil"} {
		t.Setenv("LINGSHU_PUBLIC_URL", u)
		if _, err := Load(); err == nil {
			t.Fatal("invalid public URL accepted", u)
		}
	}
}

func TestSiteDefaultsAndEnv(t *testing.T) {
	t.Setenv("LINGSHU_DATABASE_URL", "postgres://local/test")
	for _, key := range []string{"LINGSHU_SITE_NAME", "LINGSHU_SITE_ENGLISH_NAME", "LINGSHU_MAIL_FROM_NAME", "LINGSHU_PRIMARY_COLOR", "LINGSHU_LOGO_URL", "LINGSHU_STOREFRONT_DIR"} {
		t.Setenv(key, "")
	}
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Site.Name != "灵枢" || c.Site.EnglishName != "Lingshu" || c.Site.PrimaryColor != "#4d6bfe" || c.Site.LogoURL != "" || c.StorefrontDir != "" {
		t.Fatalf("defaults = %+v, storefront=%q", c.Site, c.StorefrontDir)
	}
	if c.Site.DisplayTitle() != "灵枢 Lingshu" || c.Site.EffectiveMailFrom() != "Lingshu" || c.Site.EffectiveDisplayName() != "灵枢" {
		t.Fatalf("default effective names = %q / %q / %q", c.Site.DisplayTitle(), c.Site.EffectiveMailFrom(), c.Site.EffectiveDisplayName())
	}

	t.Setenv("LINGSHU_SITE_NAME", "问渠")
	t.Setenv("LINGSHU_SITE_ENGLISH_NAME", "Wenqu")
	t.Setenv("LINGSHU_MAIL_FROM_NAME", "问渠教务")
	t.Setenv("LINGSHU_PRIMARY_COLOR", "#185F63")
	t.Setenv("LINGSHU_LOGO_URL", "/storefront/logo.svg")
	t.Setenv("LINGSHU_STOREFRONT_DIR", "/srv/lingshu/storefront")
	c, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Site.Name != "问渠" || c.Site.EnglishName != "Wenqu" || c.Site.MailFromName != "问渠教务" || c.Site.PrimaryColor != "#185f63" || c.Site.LogoURL != "/storefront/logo.svg" || c.StorefrontDir != "/srv/lingshu/storefront" {
		t.Fatalf("env site = %+v, storefront=%q", c.Site, c.StorefrontDir)
	}
	if c.Site.DisplayTitle() != "问渠 Wenqu" || c.Site.EffectiveMailFrom() != "问渠教务" || c.Site.EffectiveDisplayName() != "问渠" {
		t.Fatalf("custom effective names = %q / %q / %q", c.Site.DisplayTitle(), c.Site.EffectiveMailFrom(), c.Site.EffectiveDisplayName())
	}
	pub := c.Site.Public()
	if pub.SiteName != "问渠" || pub.SiteEnglishName != "Wenqu" || pub.PrimaryColor != "#185f63" || pub.LogoURL != "/storefront/logo.svg" {
		t.Fatalf("public = %+v", pub)
	}
}

func TestSiteValidation(t *testing.T) {
	for _, in := range []Site{
		{PrimaryColor: "blue"},
		{PrimaryColor: "#12345"},
		{LogoURL: "https://example.com/logo.svg"},
		{LogoURL: "//example.com/logo.svg"},
		{LogoURL: "/storefront/../secret.svg"},
		{LogoURL: "/storefront/logo.svg?x=1#frag"},
		{LogoURL: "/storefront\\logo.svg"},
		{Name: "bad\nname"},
		{EnglishName: strings.Repeat("a", 41)},
	} {
		if _, err := ValidateSite(in); err == nil {
			t.Fatalf("invalid site accepted: %+v", in)
		}
	}
	if got, err := ValidateSite(Site{MailFromName: "  Mailer  "}); err != nil || got.MailFromName != "Mailer" || got.EffectiveMailFrom() != "Mailer" {
		t.Fatalf("valid site: %+v %v", got, err)
	}
}
