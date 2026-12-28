package config

import (
	"os"
	"strings"
	"testing"
)

func TestLocalStartup(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"CAMPUSHUB_DSN", "CAMPUSHUB_SCHOOL", "CAMPUSHUB_ROSTER_KEY"} {
		t.Setenv(name, "")
	}
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "CAMPUSHUB_DSN") {
		t.Fatal("未提示配置缺失")
	}
	put := func(body string) {
		t.Helper()
		if err := os.WriteFile("campushub.local", []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(`{"dsn":"host=demo dbname=demo","school":"demo","rosterKey":"demo-local"}`)
	c, err := Load()
	if err != nil || c.DSN != "host=demo dbname=demo" || c.School != "demo" || c.RosterKey != "demo-local" {
		t.Fatal("未读取本机配置")
	}
	put(`{"dsn":"private-example","invalid":"private-example"}`)
	if _, err = Load(); err == nil || strings.Contains(err.Error(), "private-example") {
		t.Fatal("无效配置未拒绝或泄漏原文")
	}
	t.Setenv("CAMPUSHUB_DSN", "host=temporary")
	c, err = Load()
	if err != nil || c.DSN != "host=temporary" || c.School != "" || c.RosterKey != "" {
		t.Fatal("不应混用环境变量和本地数据库的名册密钥")
	}
}
