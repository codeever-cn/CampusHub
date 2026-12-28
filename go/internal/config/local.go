// Package config 读取后端启动配置。未显式指定数据库时才使用当前目录的本机配置。
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
)

type Settings struct {
	DSN       string `json:"dsn"`
	School    string `json:"school"`
	RosterKey string `json:"rosterKey"`
}

func Load() (Settings, error) {
	c := Settings{DSN: os.Getenv("CAMPUSHUB_DSN"), School: os.Getenv("CAMPUSHUB_SCHOOL"), RosterKey: os.Getenv("CAMPUSHUB_ROSTER_KEY")}
	path := strings.TrimSpace(os.Getenv("CAMPUSHUB_CONFIG"))
	if path != "" && (c.DSN != "" || c.RosterKey != "" || c.School != "") {
		return Settings{}, errors.New("CAMPUSHUB_CONFIG 不可与数据库、学校或名册密钥环境变量同时设置")
	}
	// 运行迁移、测试或部署时，显式指定的数据库与学校、密钥作为一组使用。
	if strings.TrimSpace(c.DSN) != "" {
		return c, nil
	}
	missing := errors.New("请设置 CAMPUSHUB_DSN，或在 go 工作目录准备 campushub.local，详见 README.md 的本地演示说明")
	if path == "" {
		path = "campushub.local"
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && path == "campushub.local" {
		return Settings{}, missing
	}
	if err != nil {
		return Settings{}, errors.New("无法读取配置文件，请检查路径和文件权限")
	}
	var local Settings
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&local) != nil || d.Decode(new(any)) != io.EOF {
		return Settings{}, errors.New("配置文件格式有误，请检查 dsn、school 和 rosterKey 字段")
	}
	if strings.TrimSpace(local.DSN) == "" {
		return Settings{}, missing
	}
	return local, nil
}
