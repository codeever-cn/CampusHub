package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"campushub/internal/config"
	"campushub/internal/identity"
	"campushub/internal/migration"
	"campushub/internal/order"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Printf("CampusHub %s schema=%03d web=%t\n", version, migration.LatestVersion, pages != nil)
		return
	}
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	opts, err := config.Server()
	if err != nil {
		log.Fatal(err)
	}
	db, err := gorm.Open(postgres.Open(cfg.DSN), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent), DisableAutomaticPing: true})
	if err != nil {
		log.Fatal("数据库连接失败，请检查 PostgreSQL 和连接配置")
	}
	pool, err := db.DB()
	if err != nil {
		log.Fatal("初始化连接池失败")
	}
	defer pool.Close()
	pool.SetMaxOpenConns(opts.MaxOpen)
	pool.SetMaxIdleConns(min(8, opts.MaxOpen))
	pool.SetConnMaxLifetime(30 * time.Minute)
	pool.SetConnMaxIdleTime(5 * time.Minute)
	check, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	err = pool.PingContext(check)
	cancel()
	if err != nil {
		log.Fatal("数据库连接失败，请检查 PostgreSQL 和连接配置")
	}
	service := identity.NewService(db)
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "check":
			if _, err = identity.NewCampusService(db, cfg.School, cfg.RosterKey); err != nil {
				log.Fatal(err)
			}
			if _, err = serverTLS(opts); err != nil {
				log.Fatal(err)
			}
			log.Printf("部署检查通过，数据库版本 %03d，内置网页 %t", migration.LatestVersion, pages != nil)
		case "migrate":
			err = migration.Run(db, identity.Schema)
			if err != nil {
				log.Fatal("迁移失败，请检查旧表结构、迁移版本及建表权限")
			}
			log.Print("数据库迁移完成")
		case "create-admin", "create-school-admin":
			create := service.CreateAdmin
			if os.Args[1] == "create-school-admin" {
				create = service.CreateSchoolAdmin
			}
			err = create(context.Background(), identity.Credentials{
				School:   cfg.School,
				Number:   os.Getenv("CAMPUSHUB_ADMIN"),
				Password: os.Getenv("CAMPUSHUB_ADMIN_PASSWORD"),
			})
			if err != nil {
				log.Fatal("管理员创建失败，请检查学校、账号、密码和数据库初始化状态")
			}
			log.Print("管理员创建完成")
		case "grant-orders", "grant-logs":
			if err = service.GrantConsole(context.Background(), cfg.School, os.Getenv("CAMPUSHUB_ADMIN"), os.Args[1]); err != nil {
				log.Fatal("授权失败，请核对管理员和学校")
			}
			log.Print("已授予指定的只读权限")
		case "grant-restriction", "grant-moderation", "grant-promotion", "grant-audit", "grant-statistics":
			grant := service.GrantRestriction
			if os.Args[1] == "grant-statistics" {
				grant = service.GrantStatistics
			}
			if os.Args[1] == "grant-audit" {
				grant = service.GrantAudit
			}
			if os.Args[1] == "grant-promotion" {
				grant = service.GrantPromotion
			}
			if os.Args[1] == "grant-moderation" {
				grant = service.GrantModeration
			}
			if err = grant(context.Background(), cfg.School, os.Getenv("CAMPUSHUB_ADMIN")); err != nil {
				log.Fatal("授权失败，请检查学校和管理员账号")
			}
			log.Print(os.Args[1], " 授权成功")
		case "grant-catalog":
			if err = service.GrantCatalog(context.Background(), cfg.School, os.Getenv("CAMPUSHUB_ADMIN")); err != nil {
				log.Fatal("校内数据授权失败，请检查学校和管理员账号")
			}
			log.Print("已授予校内数据维护权限")
		case "grant-resolver":
			if err = service.GrantResolver(context.Background(), cfg.School, os.Getenv("CAMPUSHUB_ADMIN")); err != nil {
				log.Fatal("裁定授权失败，请检查学校和管理员账号")
			}
			log.Print("已授予跑腿申诉裁定权限")
		case "grant-roster":
			if err = service.GrantRoster(context.Background(), cfg.School, os.Getenv("CAMPUSHUB_ADMIN")); err != nil {
				log.Fatal("名册授权失败，请检查学校和管理员账号")
			}
			log.Print("已授予名册导入权限")
		default:
			log.Fatal("可用命令为 version、check、migrate、create-school-admin、create-admin、grant-restriction、grant-moderation、grant-promotion、grant-audit、grant-statistics、grant-orders、grant-logs、grant-catalog、grant-resolver 或 grant-roster，直接运行启动服务")
		}
		return
	}
	service, err = identity.NewCampusService(db, cfg.School, cfg.RosterKey)
	if err != nil {
		log.Fatal(err)
	}
	gin.SetMode(gin.ReleaseMode)
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	secure, err := serverTLS(opts)
	if err != nil {
		log.Fatal(err)
	}
	listener, err := net.Listen("tcp", opts.Listen)
	if err != nil {
		log.Fatal("监听失败，请核对 CAMPUSHUB_LISTEN 地址和端口占用")
	}
	if secure != nil {
		listener = tls.NewListener(listener, secure)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	worker := func(ctx context.Context) {
		orders := order.NewService(db)
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for ctx.Err() == nil {
			scan, cancel := context.WithTimeout(ctx, 25*time.Second)
			if err := orders.Expire(scan, cfg.School); err != nil && ctx.Err() == nil {
				logger.Error("到期订单处理失败，下轮重试")
			}
			cancel()
			select {
			case <-ticker.C:
			case <-ctx.Done():
				return
			}
		}
	}
	ready := func(probe context.Context) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return service.Ready(probe)
	}
	server := http.Server{
		Addr:              opts.Listen,
		Handler:           hostHandler(proxyIP(identity.Router(service), opts.Proxy), pages, ready, logger),
		ReadHeaderTimeout: 5 * time.Second,
		MaxHeaderBytes:    32 << 10,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      25 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	logger.Info("同窗集服务已启动", "listen", opts.Listen, "version", version, "schema", migration.LatestVersion, "tls", secure != nil, "web", pages != nil)
	if err := runServer(ctx, &server, listener, worker); err != nil {
		log.Fatal("服务异常结束，请检查监听或优雅停机超时")
	}
	logger.Info("同窗集服务已停止")
}

var version = "dev"

func serverTLS(opts config.ServerOptions) (*tls.Config, error) {
	if opts.Cert == "" {
		return nil, nil
	}
	pair, err := tls.LoadX509KeyPair(opts.Cert, opts.Key)
	if err != nil {
		return nil, errors.New("HTTPS 证书和私钥无法读取或不匹配")
	}
	if pair.Leaf == nil || time.Now().Before(pair.Leaf.NotBefore) || !time.Now().Before(pair.Leaf.NotAfter) {
		return nil, errors.New("HTTPS 证书不在有效期内")
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}, nil
}
