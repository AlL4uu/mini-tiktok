package main

import (
	"context"
	"errors"
	"log"
	"mini-tiktok/config"
	"mini-tiktok/internal/cache"
	"mini-tiktok/internal/middleware"
	"mini-tiktok/internal/pkg/database"
	redispkg "mini-tiktok/internal/pkg/redis"
	"mini-tiktok/internal/pkg/storage"
	"mini-tiktok/internal/repository"
	"mini-tiktok/internal/service"
	"mini-tiktok/internal/web"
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

	bootCtx := context.Background()

	// 2. 再连接数据库（池配置 / TranslateError / Ping 收口在 database 包）
	db, err := database.InitMySQL(config.Conf.Mysql.DSN())
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	// 3. 连接 redis
	rdb, err := redispkg.InitRedis(bootCtx, config.Conf.Redis)
	if err != nil {
		log.Fatalf("Failed to connect to redis: %v", err)
	}

	// 对象存储（视频投稿上传）
	store, err := storage.NewMinIOStorage(context.Background(), config.Conf.Minio)
	if err != nil {
		log.Fatalf("Failed to init minio storage: %v", err)
	}

	// 服务注册：secret 只在这里读一次
	// - service：登录/注册签发 Token
	// - middleware：弱/强鉴权验 Token（经 RegisterRoutes 注入，handler 不存 secret）
	userRepo := repository.NewUserRepository(db)
	videoRepo := repository.NewVideoRepository(db)
	favRepo := repository.NewFavoriteRepository(db)
	followRepo := repository.NewRelationRepository(db)
	commentRepo := repository.NewCommentRepository(db)

	authSession := cache.NewAuthSession(rdb)
	userCache := cache.NewUserCache(rdb, userRepo.GetByIDs)
	videoCache := cache.NewVideoCache(rdb, videoRepo.GetVideosByIDs)
	interact := cache.NewInteractionCache(rdb, cache.NewInteractionWarmLoader(
		favRepo.ListLikedUserIDsByVideoID,
		videoRepo.GetVideoByID,
	))

	userSvc := service.NewUserService(userRepo, followRepo, userCache, authSession, config.Conf.JWT.Secret, config.Conf.JWT.TTL)
	videoSvc := service.NewVideoService(store, videoRepo, favRepo, followRepo, userCache, videoCache, interact)
	favSvc := service.NewFavoriteService(favRepo, followRepo, userCache, videoCache, interact)
	followSvc := service.NewRelationService(followRepo, userRepo, userCache)
	commentSvc := service.NewCommentService(commentRepo, userCache, videoCache, interact)

	userHandler := web.NewUserHandler(userSvc)
	videoHandler := web.NewVideoHandler(videoSvc)
	favHandler := web.NewFavoriteHandler(favSvc)
	followHdl := web.NewRelationHandler(followSvc)
	commentHdl := web.NewCommentHandler(commentSvc)

	// 3. 注册路由
	r := gin.Default()
	r.GET("/health", func(ctx *gin.Context) {
		ctx.JSON(200, gin.H{
			"code": 0,
			"msg":  "ok",
		})
	})

	web.InitRouter(
		r,
		middleware.AuthOptional(config.Conf.JWT.Secret, authSession),
		middleware.AuthRequired(config.Conf.JWT.Secret, authSession),
		userHandler, videoHandler, favHandler,
		followHdl, commentHdl,
	)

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
