package identity

import (
	"crypto/rand"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"campushub/internal/migration"
)

// 仅显式启动。每次使用独立测试 schema 和动态本机端口，避免请求开发中的服务。
func TestConsoleBrowser(t *testing.T) {
	if os.Getenv("CAMPUSHUB_TEST_BROWSER") != "1" {
		t.Skip("需要浏览器、管理端依赖和学生端 Web 构建")
	}
	for _, script := range []string{"roster", "student", "managers"} {
		t.Run(script, func(t *testing.T) {
			db := emptyDB(t)
			if err := migration.Run(db, Schema); err != nil {
				t.Fatal(err)
			}
			s, err := NewCampusService(db, "demo", strings.Repeat("k", 32))
			if err != nil {
				t.Fatal(err)
			}
			password := rand.Text() + "Aa1"
			if script == "managers" {
				if err = s.CreateSchoolAdmin(t.Context(), Credentials{"demo", "wtc", password}); err != nil {
					t.Fatal(err)
				}
				if err = s.CreateSchoolAdmin(t.Context(), Credentials{"demo", "duplicate", password}); err != errDuplicate {
					t.Fatal("不能重复初始化校级管理员")
				}
			}
			for _, name := range []string{"reviewer", "unprivileged"} {
				if err = s.CreateAdmin(t.Context(), Credentials{"demo", name, password}); err != nil {
					t.Fatal(err)
				}
			}
			if script != "managers" {
				mustExec(t, db, `INSERT INTO account_grants VALUES
                ('demo',1,'statistics.read'),('demo',1,'orders.read'),('demo',1,'catalog.manage'),
                ('demo',1,'logs.read'),('demo',1,'account.restrict'),('demo',1,'roster.import'),
                ('demo',1,'case.resolve'),('demo',1,'content.moderate'),('demo',1,'wallet.audit'),('demo',1,'promotion.manage')`)
			}
			server := httptest.NewServer(Router(s))
			defer server.Close()
			cmd := exec.CommandContext(t.Context(), "node", "e2e/"+script+".mjs")
			cmd.Dir = "../../../admin"
			cmd.Env = append(os.Environ(), "CAMPUSHUB_E2E_API="+server.URL, "CAMPUSHUB_E2E_PASSWORD="+password,
				"CAMPUSHUB_E2E_CASES=1", "CAMPUSHUB_E2E_CATALOG=1", "CAMPUSHUB_E2E_GOVERNANCE=1",
				"CAMPUSHUB_E2E_AUDIT=1", "CAMPUSHUB_E2E_STATISTICS=1", "CAMPUSHUB_E2E_CONSOLE=1", "CAMPUSHUB_E2E_PROMOTION=1")
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if err = cmd.Run(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
