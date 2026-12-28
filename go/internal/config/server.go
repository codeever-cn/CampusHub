package config

import (
	"errors"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

type ServerOptions struct {
	Listen, Cert, Key, Proxy string
	MaxOpen                  int
}

func Server() (ServerOptions, error) {
	read := func(key string) string { return strings.TrimSpace(os.Getenv("CAMPUSHUB_" + key)) }
	c := ServerOptions{Listen: read("LISTEN"), Cert: read("TLS_CERT"), Key: read("TLS_KEY"), Proxy: read("TRUSTED_PROXY"), MaxOpen: 25}
	if c.Listen == "" {
		c.Listen = "127.0.0.1:8080"
	}
	bind, err := netip.ParseAddrPort(c.Listen)
	if err != nil || bind.Port() == 0 {
		return c, errors.New("CAMPUSHUB_LISTEN 必须指定 IP 和有效端口")
	}
	if (c.Cert == "") != (c.Key == "") {
		return c, errors.New("CAMPUSHUB_TLS_CERT 与 CAMPUSHUB_TLS_KEY 需要成对设置")
	}
	if !bind.Addr().IsLoopback() && c.Cert == "" {
		return c, errors.New("非回环监听必须配置 HTTPS 证书和私钥")
	}
	if c.Proxy != "" {
		ip, err := netip.ParseAddr(c.Proxy)
		if err != nil || ip.IsUnspecified() || ip.IsMulticast() || ip.Zone() != "" {
			return c, errors.New("CAMPUSHUB_TRUSTED_PROXY 必须为单个受信任的代理 IP")
		}
		c.Proxy = ip.Unmap().String()
	}
	if value := read("DB_MAX_OPEN"); value != "" {
		c.MaxOpen, err = strconv.Atoi(value)
		if err != nil || c.MaxOpen < 1 || c.MaxOpen > 500 {
			return c, errors.New("CAMPUSHUB_DB_MAX_OPEN 应为 1 至 500")
		}
	}
	return c, nil
}
