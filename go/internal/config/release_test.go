package config

import (
	"os"
	"strings"
	"testing"
)

func TestExplicitSettingsFile(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, key := range []string{"CAMPUSHUB_DSN", "CAMPUSHUB_ROSTER_KEY", "CAMPUSHUB_SCHOOL", "CAMPUSHUB_CONFIG"} {
		t.Setenv(key, "")
	}
	t.Setenv("CAMPUSHUB_CONFIG", "setting.json")
	if err := os.WriteFile("setting.json", []byte(`{"dsn":"private-dsn","rosterKey":"demo-key","school":"demo"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("campushub.local", []byte(`{"dsn":"unrelated"}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil || cfg.DSN != "private-dsn" || cfg.School != "demo" {
		t.Fatal("指定路径没有优先于工作目录")
	}
	t.Setenv("CAMPUSHUB_DSN", "other-db")
	if _, err = Load(); err == nil || strings.Contains(err.Error(), "other-db") {
		t.Fatal("混用数据库配置应拒绝且不暴露值")
	}
	t.Setenv("CAMPUSHUB_DSN", "")
	t.Setenv("CAMPUSHUB_CONFIG", "not-found")
	if _, err = Load(); err == nil {
		t.Fatal("指定的配置缺失时不能回落到开发库")
	}
}

func TestListenerDefaultsAndTLS(t *testing.T) {
	for _, name := range []string{"CAMPUSHUB_LISTEN", "CAMPUSHUB_TLS_CERT", "CAMPUSHUB_TLS_KEY", "CAMPUSHUB_DB_MAX_OPEN", "CAMPUSHUB_TRUSTED_PROXY"} {
		t.Setenv(name, "")
	}
	cfg, err := Server()
	if err != nil || cfg.Listen != "127.0.0.1:8080" || cfg.MaxOpen < 1 {
		t.Fatal("开发环境默认值错误")
	}
	for _, addr := range []string{"localhost:8000", "0.0.0.0:8080", "192.168.1.8:443", ":0", "127.0.0.1:65536"} {
		t.Setenv("CAMPUSHUB_LISTEN", addr)
		if _, err := Server(); err == nil {
			t.Fatalf("不允许错误地址或明文对外监听 %s", addr)
		}
	}
	t.Setenv("CAMPUSHUB_LISTEN", "0.0.0.0:8443")
	t.Setenv("CAMPUSHUB_TLS_CERT", "cert")
	if _, err := Server(); err == nil {
		t.Fatal("缺少配对密钥")
	}
	t.Setenv("CAMPUSHUB_TLS_KEY", "key")
	if _, err := Server(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CAMPUSHUB_DB_MAX_OPEN", "0")
	if _, err := Server(); err == nil {
		t.Fatal("不能使用无界连接池")
	}
}
