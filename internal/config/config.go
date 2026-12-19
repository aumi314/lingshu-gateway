// Package config 从环境变量读取配置。
package config

import (
	"errors"
	"os"
	"strings"

	"github.com/aumi314/lingshu/internal/payments"
)

type Config struct {
	Listen      string // 监听地址
	DatabaseURL string
	PublicURL   string // 支付回调使用的显式外部地址
	Site        Site   // 站点品牌与展示配置，来自部署环境变量
	// StorefrontDir 非空时挂载外部静态门面；空表示使用内置灵枢门面
	StorefrontDir string
	// ProbeDisguiseFile 是模型检测伪装配置的路径（服务器上的文件，不进仓库）；空表示用简版伪装
	ProbeDisguiseFile string
}

func Load() (Config, error) {
	site, err := ValidateSite(Site{
		Name:         getenv("LINGSHU_SITE_NAME", DefaultSiteName),
		EnglishName:  getenv("LINGSHU_SITE_ENGLISH_NAME", DefaultSiteEnglishName),
		MailFromName: os.Getenv("LINGSHU_MAIL_FROM_NAME"),
		PrimaryColor: getenv("LINGSHU_PRIMARY_COLOR", DefaultPrimaryColor),
		LogoURL:      os.Getenv("LINGSHU_LOGO_URL"),
	})
	if err != nil {
		return Config{}, err
	}
	c := Config{
		Listen:        getenv("LINGSHU_LISTEN", "127.0.0.1:8300"),
		DatabaseURL:   os.Getenv("LINGSHU_DATABASE_URL"),
		PublicURL:     strings.TrimRight(os.Getenv("LINGSHU_PUBLIC_URL"), "/"),
		Site:          site,
		StorefrontDir: strings.TrimSpace(os.Getenv("LINGSHU_STOREFRONT_DIR")),

		ProbeDisguiseFile: os.Getenv("LINGSHU_PROBE_DISGUISE_FILE"),
	}
	if c.DatabaseURL == "" {
		return c, errors.New("没有设置 LINGSHU_DATABASE_URL，例如 postgres://lingshu:密码@127.0.0.1:5432/lingshu")
	}
	if c.PublicURL != "" {
		if err := payments.ValidatePublicURL(c.PublicURL); err != nil {
			return c, err
		}
	}
	return c, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
