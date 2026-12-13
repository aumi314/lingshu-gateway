package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
)

const SettingKeySiteBranding = "site_branding"

const (
	BrandingPresetDefault       = "default"
	BrandingPresetAcademicSplit = "academic-split"

	LogoStyleLingshu = "lingshu"
	LogoStyleWenqu   = "wenqu"
)

// Branding 是公开的站点品牌与外观配置（白名单字段，存 settings.site_branding）。
type Branding struct {
	SiteName           string `json:"site_name"`
	SiteEnglishName    string `json:"site_english_name"`
	MailFromName       string `json:"mail_from_name"`
	Preset             string `json:"preset"`
	LogoStyle          string `json:"logo_style"`
	LoginTitle         string `json:"login_title"`
	LoginSubtitle      string `json:"login_subtitle"`
	LoginSlogan        string `json:"login_slogan"`
	AccountLabel       string `json:"account_label"`
	AccountPlaceholder string `json:"account_placeholder"`
	LoginFooter        string `json:"login_footer"`
}

func DefaultBranding() Branding {
	return Branding{
		SiteName:        "灵枢",
		SiteEnglishName: "Lingshu",
		Preset:          BrandingPresetDefault,
		LogoStyle:       LogoStyleLingshu,
	}
}

// DisplayTitle 返回浏览器标签页标题，如 "灵枢 Lingshu" 或 "问渠 Wenqu"。
func (b Branding) DisplayTitle() string {
	zh := strings.TrimSpace(b.SiteName)
	en := strings.TrimSpace(b.SiteEnglishName)
	switch {
	case zh != "" && en != "" && !strings.EqualFold(zh, en):
		return zh + " " + en
	case zh != "":
		return zh
	case en != "":
		return en
	default:
		return "灵枢 Lingshu"
	}
}

// EffectiveMailFrom 返回发件人显示名与系统邮件里的品牌名。
func (b Branding) EffectiveMailFrom() string {
	for _, s := range []string{b.MailFromName, b.SiteEnglishName, b.SiteName} {
		if v := strings.TrimSpace(s); v != "" {
			return v
		}
	}
	return "Lingshu"
}

// EffectiveDisplayName 返回中文优先的站点名，用于中文邮件正文等场景。
func (b Branding) EffectiveDisplayName() string {
	for _, s := range []string{b.SiteName, b.SiteEnglishName} {
		if v := strings.TrimSpace(s); v != "" {
			return v
		}
	}
	return "灵枢"
}

func cleanSingleLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == '\t' || unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

func cleanMultiLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	lines := strings.Split(s, "\n")
	var out []string
	for _, line := range lines {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return strings.Join(out, "\n")
}

// ValidateBranding 清洗并校验站点品牌配置，拒绝超长或未知预设。
func ValidateBranding(in Branding) (Branding, error) {
	def := DefaultBranding()
	out := Branding{
		SiteName:           cleanSingleLine(in.SiteName),
		SiteEnglishName:    cleanSingleLine(in.SiteEnglishName),
		MailFromName:       cleanSingleLine(in.MailFromName),
		Preset:             strings.TrimSpace(in.Preset),
		LogoStyle:          strings.TrimSpace(in.LogoStyle),
		LoginTitle:         cleanSingleLine(in.LoginTitle),
		LoginSubtitle:      cleanSingleLine(in.LoginSubtitle),
		LoginSlogan:        cleanMultiLine(in.LoginSlogan),
		AccountLabel:       cleanSingleLine(in.AccountLabel),
		AccountPlaceholder: cleanSingleLine(in.AccountPlaceholder),
		LoginFooter:        cleanSingleLine(in.LoginFooter),
	}
	if out.SiteName == "" && out.SiteEnglishName == "" {
		out.SiteName = def.SiteName
		out.SiteEnglishName = def.SiteEnglishName
	}
	if out.Preset == "" {
		out.Preset = def.Preset
	}
	if out.Preset != BrandingPresetDefault && out.Preset != BrandingPresetAcademicSplit {
		return Branding{}, errors.New("外观主题只支持 default 或 academic-split")
	}
	if out.LogoStyle == "" {
		if out.Preset == BrandingPresetAcademicSplit {
			out.LogoStyle = LogoStyleWenqu
		} else {
			out.LogoStyle = def.LogoStyle
		}
	}
	if out.LogoStyle != LogoStyleLingshu && out.LogoStyle != LogoStyleWenqu {
		return Branding{}, errors.New("标志样式只支持 lingshu 或 wenqu")
	}
	limits := []struct {
		name string
		val  string
		max  int
	}{
		{"站点名称", out.SiteName, 40},
		{"英文名称", out.SiteEnglishName, 40},
		{"邮件发件名", out.MailFromName, 40},
		{"登录页标题", out.LoginTitle, 60},
		{"登录页副标题", out.LoginSubtitle, 120},
		{"左侧标语", out.LoginSlogan, 200},
		{"账号标签", out.AccountLabel, 40},
		{"账号占位提示", out.AccountPlaceholder, 80},
		{"底部提示", out.LoginFooter, 160},
	}
	for _, item := range limits {
		if len([]rune(item.val)) > item.max {
			return Branding{}, errors.New(item.name + "过长")
		}
	}
	return out, nil
}

// Branding 读取站点品牌配置，未配置或损坏时回退到默认值。
func (s *Store) Branding(ctx context.Context) Branding {
	def := DefaultBranding()
	if s == nil {
		return def
	}
	raw, err := s.Setting(ctx, SettingKeySiteBranding)
	if err != nil || strings.TrimSpace(raw) == "" {
		return def
	}
	var b Branding
	if err := json.Unmarshal([]byte(raw), &b); err != nil {
		return def
	}
	valid, err := ValidateBranding(b)
	if err != nil {
		return def
	}
	return valid
}
