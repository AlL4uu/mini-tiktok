package main

import (
	"context"
	"errors"
	"log"
	"mini-tiktok/config"
	"mini-tiktok/internal/pkg/database"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	// 1. 先加载配置
	if err := config.Init("./config"); err != nil {
		log.Fatalf("Failed to init config: %v", err)
	}

	// 2. 再连接数据库（池配置 / TranslateError / Ping 收口在 database 包）
	db, err := database.InitMySQL(config.Conf.Mysql.DSN())
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	_ = db
	
	// 3. 注册路由
	r := gin.Default()
	r.GET("/health", func(ctx *gin.Context) {
		ctx.JSON(200, gin.H{
			"code": 0,
			"msg":  "ok",
		})
	})

	// 4. 异步启动 HTTP 服务（带优雅停机）
	srv := &http.Server{
		Addr:    ":" + config.Conf.Server.Port,
		Handler: r,
	}
	go func() {
		log.Printf("Server listening on :%s", config.Conf.Server.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Listen error: %v", err)
		}
	}()

	// 5. 监听退出信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Failed to shutdown server: %v", err)
	}
	log.Println("Server exited")
}
