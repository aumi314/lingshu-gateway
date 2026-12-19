package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/aumi314/lingshu/internal/config"
	"github.com/aumi314/lingshu/internal/payments"
)

func TestSiteConfigSettingsAndLegacyBranding(t *testing.T) {
	site := config.Site{Name: "示例站", EnglishName: "Example", MailFromName: "示例邮件", PrimaryColor: "#123456", LogoURL: "/storefront/logo.svg"}
	e := newEnvWith(t, func(s *Server) { s.Site = site })
	ctx := context.Background()
	const legacy = `{"site_name":"旧品牌","preset":"legacy"}`
	if _, err := e.store.Pool.Exec(ctx, `INSERT INTO settings(key,value) VALUES('site_branding',$1)`, legacy); err != nil {
		t.Fatal(err)
	}

	resp, err := http.Get(e.srv.URL + "/api/site-config")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("site-config = %d %v %s", resp.StatusCode, resp.Header, raw)
	}
	var public map[string]any
	if err := json.Unmarshal(raw, &public); err != nil {
		t.Fatal(err)
	}
	if len(public) != 4 || public["site_name"] != "示例站" || public["site_english_name"] != "Example" || public["primary_color"] != "#123456" || public["logo_url"] != "/storefront/logo.svg" {
		t.Fatalf("public site config = %v", public)
	}

	admin := e.login("admin")
	var settings map[string]any
	if code, body := admin.do("GET", "/api/admin/settings", nil, &settings); code != 200 {
		t.Fatalf("admin settings = %d %s", code, body)
	}
	if _, ok := settings["branding"]; ok {
		t.Fatalf("admin settings still returns branding: %v", settings["branding"])
	}
	for _, payload := range []map[string]any{
		{"branding": map[string]any{"site_name": "x"}},
		{"branding": nil},
	} {
		if code, body := admin.do("PUT", "/api/admin/settings", payload, nil); code != 400 {
			t.Fatalf("PUT settings with branding = %d %s", code, body)
		}
	}
	if code, body := admin.do("PUT", "/api/admin/settings", map[string]any{"announcement": "维护通知"}, nil); code != 200 {
		t.Fatalf("normal settings update = %d %s", code, body)
	}
	var got string
	if err := e.store.Pool.QueryRow(ctx, `SELECT value FROM settings WHERE key='site_branding'`).Scan(&got); err != nil || got != legacy {
		t.Fatalf("legacy site_branding changed: %q %v", got, err)
	}

	pageResp, err := http.Get(e.srv.URL + "/console")
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(pageResp.Body)
	pageResp.Body.Close()
	if pageResp.StatusCode != 200 || !strings.Contains(string(page), "<title>示例站 Example</title>") || !strings.Contains(string(page), `"site_name":"示例站"`) || !strings.Contains(string(page), `href="/storefront/logo.svg"`) {
		t.Fatalf("console page not branded: %d %s", pageResp.StatusCode, page)
	}
}

func TestMailAndPaymentUseSiteBranding(t *testing.T) {
	site := config.Site{Name: "示例站", EnglishName: "Example", MailFromName: "示例邮件", PrimaryColor: "#123456"}
	e := newEnvWith(t, func(s *Server) { s.Site = site })
	ctx := context.Background()
	_, _ = setupMail(t, e)
	var captured struct {
		Subject string
		Body    string
		From    string
	}
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Message struct {
				Subject string
				Body    struct{ Content string }
				From    struct {
					EmailAddress struct{ Name string }
				}
			}
		}
		json.NewDecoder(r.Body).Decode(&payload)
		captured.Subject = payload.Message.Subject
		captured.Body = payload.Message.Body.Content
		captured.From = payload.Message.From.EmailAddress.Name
		w.WriteHeader(202)
	}))
	defer graph.Close()
	e.api.mail.graphURL = graph.URL
	account := addMail(t, e, "valid", 0)
	e.api.mail.token(ctx, e.store, account, true)
	e.store.MailResult(ctx, account.ID, "authorized", "", true)
	e.store.Pool.Exec(ctx, `UPDATE users SET role='super_admin' WHERE id=1`)
	admin := e.login("admin")
	if code, body := admin.do("POST", "/api/admin/mail-accounts/"+strconv.FormatInt(account.ID, 10)+"/test", map[string]string{"recipient": "receiver@example.com"}, nil); code != 200 {
		t.Fatalf("test mail = %d %s", code, body)
	}
	if captured.From != "示例邮件" || !strings.Contains(captured.Subject, "示例邮件") || !strings.Contains(captured.Body, "示例邮件") {
		t.Fatalf("test mail branding = %+v", captured)
	}

	// 邮箱注册验证码的主题和正文使用中文站点名。
	e.store.Pool.Exec(ctx, `INSERT INTO settings(key,value) VALUES('registration_enabled','true'),('registration_email_required','true') ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`)
	anon := e.client()
	challenge := e.api.guard.newChallenge()
	if code, body := anon.do("POST", "/api/auth/email-code", map[string]string{"email": "person@example.com", "captcha_token": challenge, "captcha_nonce": solve(challenge)}, nil); code != 200 {
		t.Fatalf("email-code = %d %s", code, body)
	}
	if captured.Subject != "示例站 注册验证码" || !strings.Contains(captured.Body, "你的 示例站 注册验证码是") {
		t.Fatalf("verification mail branding = %+v", captured)
	}

	// 支付商品名使用发件名配置（未配置发件名时回退英文名）。
	admin = e.login("admin")
	configurePayment(t, e, admin, "epay")
	e.store.Pool.Exec(ctx, `INSERT INTO settings(key,value) VALUES('payment_enabled','true') ON CONFLICT(key) DO UPDATE SET value='true'`)
	bob := e.login("bob")
	var order payments.Order
	if code, body := bob.do("POST", "/api/me/topups", map[string]any{"provider": "epay", "method": "alipay", "credit_usd": "2", "request_key": "site-branding-order"}, &order); code != 200 {
		t.Fatalf("create topup = %d %s", code, body)
	}
	var action payments.Action
	if code, body := bob.do("POST", "/api/me/topups/"+order.ID+"/checkout", nil, &action); code != 200 {
		t.Fatalf("checkout = %d %s", code, body)
	}
	if action.Fields["name"] != "示例邮件 API 钱包充值" {
		t.Fatalf("payment product name = %q", action.Fields["name"])
	}
}
