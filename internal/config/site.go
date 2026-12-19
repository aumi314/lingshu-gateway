package config

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

const (
	DefaultSiteName        = "灵枢"
	DefaultSiteEnglishName = "Lingshu"
	DefaultPrimaryColor    = "#4d6bfe"
)

var primaryColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Site 是部署环境提供的站点品牌配置；零值按默认灵枢处理。
type Site struct {
	Name         string
	EnglishName  string
	MailFromName string
	PrimaryColor string
	LogoURL      string
}

// SiteConfig 是公开给前端展示的站点字段，不包含邮件发件名等内部配置。
type SiteConfig struct {
	SiteName        string `json:"site_name"`
	SiteEnglishName string `json:"site_english_name"`
	PrimaryColor    string `json:"primary_color"`
	LogoURL         string `json:"logo_url"`
}

func DefaultSite() Site {
	return Site{
		Name:         DefaultSiteName,
		EnglishName:  DefaultSiteEnglishName,
		PrimaryColor: DefaultPrimaryColor,
	}
}

// Normalized 补齐空字段，不校验显式传入的值；加载配置时应调用 ValidateSite。
func (s Site) Normalized() Site {
	d := DefaultSite()
	out := s
	out.Name = strings.TrimSpace(out.Name)
	out.EnglishName = strings.TrimSpace(out.EnglishName)
	out.MailFromName = strings.TrimSpace(out.MailFromName)
	out.PrimaryColor = strings.TrimSpace(out.PrimaryColor)
	out.LogoURL = strings.TrimSpace(out.LogoURL)
	if out.Name == "" {
		out.Name = d.Name
	}
	if out.EnglishName == "" {
		out.EnglishName = d.EnglishName
	}
	if out.PrimaryColor == "" {
		out.PrimaryColor = d.PrimaryColor
	}
	out.PrimaryColor = strings.ToLower(out.PrimaryColor)
	return out
}

func cleanSiteLabel(name, value string) (string, error) {
	value = strings.TrimSpace(value)
	for _, r := range value {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%s不能包含控制字符", name)
		}
	}
	if len([]rune(value)) > 40 {
		return "", fmt.Errorf("%s最多 40 个字符", name)
	}
	return value, nil
}

func validateLogoURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if len([]rune(raw)) > 512 {
		return "", errors.New("LINGSHU_LOGO_URL 最多 512 个字符")
	}
	if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return "", errors.New("LINGSHU_LOGO_URL 必须是同源根路径，以 / 开头且不能以 // 开头")
	}
	for _, r := range raw {
		if unicode.IsControl(r) || r == '\\' || unicode.IsSpace(r) {
			return "", errors.New("LINGSHU_LOGO_URL 不能包含控制字符、空白或反斜杠")
		}
	}
	lower := strings.ToLower(raw)
	if strings.Contains(lower, "%2e") || strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") || strings.Contains(lower, "%00") {
		return "", errors.New("LINGSHU_LOGO_URL 不能包含编码分隔符")
	}
	u, err := url.Parse(raw)
	if err != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Path == "" {
		return "", errors.New("LINGSHU_LOGO_URL 必须是同源根路径")
	}
	for _, r := range u.Path {
		if unicode.IsControl(r) || r == '\\' || unicode.IsSpace(r) {
			return "", errors.New("LINGSHU_LOGO_URL 不能包含控制字符、空白或反斜杠")
		}
	}
	for _, seg := range strings.Split(strings.TrimPrefix(u.Path, "/"), "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", errors.New("LINGSHU_LOGO_URL 不能包含空路径段或点段")
		}
	}
	return u.String(), nil
}

// ValidateSite 校验部署环境里的站点配置，并补上默认值。
func ValidateSite(in Site) (Site, error) {
	d := DefaultSite()
	out := d
	var err error
	if out.Name, err = cleanSiteLabel("LINGSHU_SITE_NAME", in.Name); err != nil {
		return Site{}, err
	}
	if out.Name == "" {
		out.Name = d.Name
	}
	if out.EnglishName, err = cleanSiteLabel("LINGSHU_SITE_ENGLISH_NAME", in.EnglishName); err != nil {
		return Site{}, err
	}
	if out.EnglishName == "" {
		out.EnglishName = d.EnglishName
	}
	if out.MailFromName, err = cleanSiteLabel("LINGSHU_MAIL_FROM_NAME", in.MailFromName); err != nil {
		return Site{}, err
	}
	out.PrimaryColor = strings.TrimSpace(in.PrimaryColor)
	if out.PrimaryColor == "" {
		out.PrimaryColor = d.PrimaryColor
	}
	if !primaryColorPattern.MatchString(out.PrimaryColor) {
		return Site{}, errors.New("LINGSHU_PRIMARY_COLOR 必须是 #rrggbb 格式的颜色")
	}
	out.PrimaryColor = strings.ToLower(out.PrimaryColor)
	if out.LogoURL, err = validateLogoURL(in.LogoURL); err != nil {
		return Site{}, err
	}
	return out, nil
}

// DisplayTitle 返回浏览器标签页标题，如 "灵枢 Lingshu"。
func (s Site) DisplayTitle() string {
	s = s.Normalized()
	switch {
	case s.Name != "" && s.EnglishName != "" && !strings.EqualFold(s.Name, s.EnglishName):
		return s.Name + " " + s.EnglishName
	case s.Name != "":
		return s.Name
	default:
		return s.EnglishName
	}
}

// EffectiveMailFrom 返回发件人显示名与系统邮件里的品牌名。
func (s Site) EffectiveMailFrom() string {
	s = s.Normalized()
	for _, v := range []string{s.MailFromName, s.EnglishName, s.Name} {
		if v != "" {
			return v
		}
	}
	return DefaultSiteEnglishName
}

// EffectiveDisplayName 返回中文优先的站点名，用于中文邮件正文等场景。
func (s Site) EffectiveDisplayName() string {
	s = s.Normalized()
	if s.Name != "" {
		return s.Name
	}
	if s.EnglishName != "" {
		return s.EnglishName
	}
	return DefaultSiteName
}

// Public 返回公开接口和页面注入使用的展示字段。
func (s Site) Public() SiteConfig {
	s = s.Normalized()
	return SiteConfig{
		SiteName:        s.Name,
		SiteEnglishName: s.EnglishName,
		PrimaryColor:    s.PrimaryColor,
		LogoURL:         s.LogoURL,
	}
}
