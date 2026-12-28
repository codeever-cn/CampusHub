package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"path"
	"regexp"
	"strings"
	"time"
)

// 仅发布构建包含网页。开发时两个 Vite 服务独立运行。
var pages fs.FS

// 只信任指定的上一跳代理，代理必须覆盖请求自带的 X-Real-IP。
func proxyIP(next http.Handler, trusted string) http.Handler {
	if trusted == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		if err == nil && peer.Addr().Unmap().String() == trusted && len(r.Header.Values("X-Real-IP")) == 1 {
			if ip, err := netip.ParseAddr(r.Header.Get("X-Real-IP")); err == nil && ip.Zone() == "" && !ip.IsUnspecified() && !ip.IsMulticast() {
				r = r.WithContext(r.Context())
				r.RemoteAddr = netip.AddrPortFrom(ip.Unmap(), peer.Port()).String()
			}
		}
		next.ServeHTTP(w, r)
	})
}

var inlineScript = regexp.MustCompile("(?s)<script>(.*?)</script>")
var types = map[string]string{
	".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8",
	".jpg": "image/jpeg", ".png": "image/png", ".svg": "image/svg+xml", ".woff2": "font/woff2",
}

func webPage(w http.ResponseWriter, r *http.Request, files fs.FS) {
	if files == nil || r.Method != "GET" && r.Method != "HEAD" {
		http.NotFound(w, r)
		return
	}
	if r.URL.Path == "/admin" {
		http.Redirect(w, r, "/admin/", http.StatusPermanentRedirect)
		return
	}
	dir, name := "student/", strings.TrimPrefix(r.URL.Path, "/")
	if strings.HasPrefix(name, "admin/") {
		dir, name = "admin/", strings.TrimPrefix(name, "admin/")
	}
	if name == "" {
		name = "index.html"
	}
	contentType := types[path.Ext(name)]
	if name == "index.html" {
		contentType = "text/html; charset=utf-8"
	} else if contentType == "" || !(strings.HasPrefix(name, "assets/") || strings.HasPrefix(name, "static/")) {
		http.NotFound(w, r)
		return
	}
	if !fs.ValidPath(name) || strings.Contains(name, "\\") {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(files, dir+name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-cache")
	if name == "index.html" {
		// uni-app 的内联视口脚本按构建内容逐段授权，不允许任意内联脚本。
		scripts := "'self'"
		for _, match := range inlineScript.FindAllSubmatch(data, -1) {
			sum := sha256.Sum256(bytes.ReplaceAll(match[1], []byte("\r\n"), []byte("\n")))
			scripts += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src "+scripts+"; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	} else if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

type responseStatus struct {
	http.ResponseWriter
	code int
}

func (w *responseStatus) WriteHeader(code int) {
	if w.code == 0 {
		w.code = code
		w.ResponseWriter.WriteHeader(code)
	}
}
func (w *responseStatus) Write(p []byte) (int, error) {
	if w.code == 0 {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(p)
}
func (w *responseStatus) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func hostHandler(api http.Handler, files fs.FS, ready func(context.Context) error, log *slog.Logger) http.Handler {
	guarded := http.NewCrossOriginProtection().Handler(api)
	return http.HandlerFunc(func(base http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := rand.Text()
		h := base.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Request-ID", id)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		if r.TLS != nil {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		w := &responseStatus{ResponseWriter: base}
		group := "web"
		switch {
		case r.URL.Path == "/healthz" || r.URL.Path == "/readyz":
			group = "health"
			h.Set("Content-Type", "application/json")
			if r.Method != "GET" && r.Method != "HEAD" {
				w.WriteHeader(405)
				break
			}
			if r.URL.Path == "/healthz" {
				w.Write([]byte(`{"status":"ok"}`))
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if ready(ctx) != nil {
				w.WriteHeader(503)
				w.Write([]byte(`{"status":"unavailable"}`))
			} else {
				w.Write([]byte(`{"status":"ready"}`))
				return
			}
		case strings.HasPrefix(r.URL.Path, "/api/"):
			group = "api"
			if strings.HasPrefix(r.URL.Path, "/api/v2/admin/") {
				group = "admin"
			}
			guarded.ServeHTTP(w, r)
		default:
			webPage(w, r, files)
		}
		if group == "web" && w.code < 400 {
			return
		}
		// 仅记录固定分类、结果和服务端生成的编号。用户输入不能成为日志字段。
		level := slog.LevelInfo
		if w.code >= 500 {
			level = slog.LevelError
		} else if w.code == 429 || time.Since(start) > 2*time.Second {
			level = slog.LevelWarn
		}
		log.Log(r.Context(), level, "request", "request_id", id, "group", group, "status", w.code, "elapsed_ms", time.Since(start).Milliseconds())
	})
}

func runServer(ctx context.Context, srv *http.Server, l net.Listener, worker func(context.Context)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); worker(ctx) }()
	result := make(chan error, 1)
	go func() { result <- srv.Serve(l) }()
	select {
	case err := <-result:
		cancel()
		<-done
		return err
	case <-ctx.Done():
		drain, stop := context.WithTimeout(context.Background(), 25*time.Second)
		defer stop()
		if err := srv.Shutdown(drain); err != nil {
			srv.Close()
			return err
		}
		if err := <-result; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		select {
		case <-done:
			return nil
		case <-drain.Done():
			return drain.Err()
		}
	}
}
