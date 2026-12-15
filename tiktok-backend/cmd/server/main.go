package main

import (
	"context"
	"errors"
	"log"
	"mini-tiktok/config"
	"mini-tiktok/internal/cache"
	"mini-tiktok/internal/middleware"
	"mini-tiktok/internal/pkg/database"
	kafkapkg "mini-tiktok/internal/pkg/kafka"
	redispkg "mini-tiktok/internal/pkg/redis"
	"mini-tiktok/internal/pkg/storage"
	"mini-tiktok/internal/repository"
	"mini-tiktok/internal/service"
	"mini-tiktok/internal/web"
	"mini-tiktok/internal/worker"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
)

func main() {
	if err := config.Init("./config"); err != nil {
		log.Fatalf("Failed to init config: %v", err)
	}

	bootCtx := context.Background()
	cfg := config.Conf

	db, err := database.InitMySQL(cfg.Mysql.DSN())
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	rdb, err := redispkg.InitRedis(bootCtx, cfg.Redis)
	if err != nil {
		if sqlDB, e := db.DB(); e == nil {
			_ = sqlDB.Close()
		}
		log.Fatalf("Failed to connect to redis: %v", err)
	}

	producer := kafkapkg.NewProducer(cfg.Kafka.Brokers)

	store, err := storage.NewMinIOStorage(bootCtx, cfg.Minio)
	if err != nil {
		if sqlDB, e := db.DB(); e == nil {
			_ = sqlDB.Close()
		}
		_ = redispkg.Close(rdb)
		_ = producer.Close()
		log.Fatalf("Failed to init minio storage: %v", err)
	}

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

	topic := cfg.Kafka.InteractionTopic
	userSvc := service.NewUserService(userRepo, followRepo, userCache, authSession, cfg.JWT.Secret, cfg.JWT.TTL)
	videoSvc := service.NewVideoService(store, videoRepo, favRepo, followRepo, userCache, videoCache, interact)
	favSvc := service.NewFavoriteService(favRepo, followRepo, userCache, videoCache, interact, producer, topic)
	followSvc := service.NewRelationService(followRepo, userRepo, userCache)
	commentSvc := service.NewCommentService(commentRepo, userCache, videoCache, interact)

	userHandler := web.NewUserHandler(userSvc)
	videoHandler := web.NewVideoHandler(videoSvc)
	favHandler := web.NewFavoriteHandler(favSvc)
	followHdl := web.NewRelationHandler(followSvc)
	commentHdl := web.NewCommentHandler(commentSvc)

	workerCtx, workerCancel := context.WithCancel(context.Background())
	kafkaReader := kafkapkg.NewConsumer(cfg.Kafka.Brokers, topic, cfg.Kafka.GroupID)
	interactionWorker := worker.NewInteractionConsumer(kafkaReader, favRepo, interact)
	go interactionWorker.Run(workerCtx)

	r := gin.Default()
	r.GET("/health", func(ctx *gin.Context) {
		ctx.JSON(200, gin.H{
			"code": 0,
			"msg":  "ok",
		})
	})

	web.InitRouter(
		r,
		middleware.AuthOptional(cfg.JWT.Secret, authSession),
		middleware.AuthRequired(cfg.JWT.Secret, authSession),
		userHandler, videoHandler, favHandler,
		followHdl, commentHdl,
	)

	srv := &http.Server{
		Addr:    ":" + cfg.Server.Port,
		Handler: r,
	}
	go func() {
		log.Printf("Server listening on :%s", cfg.Server.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Listen error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")
	workerCancel()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown server: %v", err)
	}
	if err := interactionWorker.Close(); err != nil {
		log.Printf("kafka worker close: %v", err)
	}
	if err := producer.Close(); err != nil {
		log.Printf("kafka producer close: %v", err)
	}
	if err := redispkg.Close(rdb); err != nil {
		log.Printf("redis close: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		_ = sqlDB.Close()
	}
	log.Println("Server exited")
}
