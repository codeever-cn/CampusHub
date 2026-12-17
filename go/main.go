package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"campushub/internal/identity"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func main() {
	dsn := os.Getenv("CAMPUSHUB_DSN")
	if dsn == "" {
		log.Fatal("请设置 CAMPUSHUB_DSN")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		log.Fatal("数据库连接失败，请检查 PostgreSQL 和连接配置")
	}
	service := identity.NewService(db)
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "migrate":
			err = db.Transaction(func(tx *gorm.DB) error { return tx.Exec(identity.Schema).Error })
			if err != nil {
				log.Fatal("初始化失败，请检查数据库是否为空及建表权限")
			}
			log.Print("身份模块初始化完成")
		case "create-admin":
			err = service.CreateAdmin(context.Background(), identity.Credentials{
				School:   os.Getenv("CAMPUSHUB_SCHOOL"),
				Number:   os.Getenv("CAMPUSHUB_ADMIN"),
				Password: os.Getenv("CAMPUSHUB_ADMIN_PASSWORD"),
			})
			if err != nil {
				log.Fatal("管理员创建失败，请检查学校、账号、密码和数据库初始化状态")
			}
			log.Print("管理员创建完成")
		default:
			log.Fatal("可用命令为 migrate 或 create-admin，直接运行启动服务")
		}
		return
	}
	gin.SetMode(gin.ReleaseMode)
	server := http.Server{
		Addr:         "127.0.0.1:8080",
		Handler:      identity.Router(service),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	log.Print("同窗集 API 正在启动，监听 ", server.Addr)
	log.Fatal(server.ListenAndServe())
}
