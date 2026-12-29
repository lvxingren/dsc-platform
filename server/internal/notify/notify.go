// Package notify Webhook 通知：扫描终态推送，配置存 app_settings。
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"dsc-platform/server/internal/store"
)

const SettingKey = "webhook"

// Config Webhook 配置（存 app_settings.value JSON）。
type Config struct {
	Enabled  bool   `json:"enabled"`
	URL      string `json:"url"`
	OnDone   bool   `json:"on_done"`
	OnFailed bool   `json:"on_failed"`
}

// Validate 校验 URL 合法性（仅 http/https）。
func (c Config) Validate() error {
	if !c.Enabled {
		return nil
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("webhook URL 必须是合法的 http/https 地址")
	}
	return nil
}

// Load 读取配置（未配置返回零值）。
func Load(ctx context.Context, s *store.Store) (Config, error) {
	var c Config
	raw, err := s.GetSetting(ctx, SettingKey)
	if err != nil || raw == "" {
		return c, err
	}
	err = json.Unmarshal([]byte(raw), &c)
	return c, err
}

// Save 校验并保存配置。
func Save(ctx context.Context, s *store.Store, c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	buf, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return s.SetSetting(ctx, SettingKey, string(buf))
}

// Send POST JSON 到 webhook，5s 超时；非 2xx 视为失败。
func Send(ctx context.Context, webhookURL string, payload any) error {
	buf, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(buf))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "dsc-platform-notify/1.0")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook 返回 %d", resp.StatusCode)
	}
	return nil
}
