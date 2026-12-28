package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestHostBoundaries(t *testing.T) {
	pages := fstest.MapFS{
		"student/index.html":         {Data: []byte("student")},
		"student/static/icon.png":    {Data: []byte("png")},
		"admin/index.html":           {Data: []byte("admin")},
		"admin/assets/test.js":       {Data: []byte("script")},
		"admin/assets/hidden.js.map": {Data: []byte("source")},
		"student/campushub.local":    {Data: []byte("secret")},
	}
	var log bytes.Buffer
	fail := false
	host := hostHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/me" {
			w.WriteHeader(401)
			return
		}
		http.NotFound(w, r)
	}), pages, func(ctx context.Context) error {
		if fail {
			return errors.New("private-dsn")
		}
		return nil
	}, slog.New(slog.NewJSONHandler(&log, nil)))
	for _, test := range []struct {
		path   string
		status int
		body   string
	}{
		{"/", 200, "student"}, {"/admin/", 200, "admin"}, {"/admin", 308, ""}, {"/static/icon.png", 200, "png"},
		{"/admin/assets/test.js", 200, "script"}, {"/admin/assets/hidden.js.map", 404, ""}, {"/admin/assets/", 404, ""},
		{"/campushub.local", 404, ""}, {"/admin/../campushub.local", 404, ""}, {"/admin/.git/config", 404, ""},
		{"/api/v2/me?q=private-number", 401, ""}, {"/api/v1/login", 404, ""}, {"/healthz", 200, "ok"}, {"/readyz", 200, "ready"},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", test.path, nil)
		req.Header.Set("Authorization", "Bearer secret-token")
		req.Header.Set("X-Request-ID", "private-number")
		host.ServeHTTP(w, req)
		if w.Code != test.status || !strings.Contains(w.Body.String(), test.body) || strings.Contains(w.Body.String(), "secret") {
			t.Fatalf("%s %d %s", test.path, w.Code, w.Body)
		}
		if w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("X-Request-ID") == "" {
			t.Fatal("缺少安全响应头或请求编号")
		}
		if test.path == "/" && (!strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") || !strings.Contains(w.Header().Get("Cache-Control"), "no-cache")) {
			t.Fatal("首页安全和更新策略错误")
		}
	}
	fail = true
	for url, status := range map[string]int{"/healthz": 200, "/readyz": 503} {
		w := httptest.NewRecorder()
		host.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
		if w.Code != status || strings.Contains(w.Body.String(), "private-dsn") {
			t.Fatal("应区分存活和可用状态，拒绝暴露数据库异常")
		}
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v2/login", strings.NewReader("demo-password"))
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	host.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal("应拒绝跨站写请求")
	}
	if !strings.Contains(log.String(), "request_id") {
		t.Fatal("未记录请求编号")
	}
	for _, secret := range []string{"private-number", "private-dsn", "demo-password", "secret-token"} {
		if strings.Contains(log.String(), secret) {
			t.Fatal("请求日志泄露敏感字段")
		}
	}
}

func TestShutdownDrains(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	started, finish := make(chan struct{}), make(chan struct{})
	workerDone := make(chan struct{})
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-finish
		w.WriteHeader(204)
	})}
	stopped := make(chan error, 1)
	go func() {
		stopped <- runServer(ctx, srv, l, func(ctx context.Context) { <-ctx.Done(); close(workerDone) })
	}()
	response := make(chan error, 1)
	go func() {
		c := &http.Client{Timeout: 3 * time.Second}
		r, err := c.Get("http://" + l.Addr().String())
		if err == nil {
			r.Body.Close()
			if r.StatusCode != 204 {
				err = fmt.Errorf("got %d", r.StatusCode)
			}
		}
		response <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second * 3):
		t.Fatal("未启动服务")
	}
	cancel()
	select {
	case <-workerDone:
	case <-time.After(time.Second):
		t.Fatal("后台任务未停止")
	}
	select {
	case <-stopped:
		t.Fatal("请求完成前服务已退出")
	default:
	}
	close(finish)
	if err := <-response; err != nil {
		t.Fatal(err)
	}
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
}

func TestOnlyExplicitProxyCanSupplyIP(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(r.RemoteAddr)) })
	for _, tc := range []struct{ trusted, ip, want string }{
		{"", "192.0.2.20", "127.0.0.1:91"},
		{"127.0.0.2", "192.0.2.20", "127.0.0.1:91"},
		{"127.0.0.1", "192.0.2.20", "192.0.2.20:91"},
		{"127.0.0.1", "198.51.100.2,192.0.2.20", "127.0.0.1:91"},
	} {
		r := httptest.NewRequest("POST", "/api/v2/login", nil)
		r.RemoteAddr = "127.0.0.1:91"
		r.Header.Set("X-Real-IP", tc.ip)
		w := httptest.NewRecorder()
		proxyIP(next, tc.trusted).ServeHTTP(w, r)
		if w.Body.String() != tc.want {
			t.Fatal("来源地址错误", w.Body.String())
		}
	}
}
