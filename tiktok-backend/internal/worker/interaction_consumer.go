package worker

import (
	"context"
	"encoding/json"
	"errors"
	"log"

	"mini-tiktok/internal/cache"
	"mini-tiktok/internal/dto"
	kafkapkg "mini-tiktok/internal/pkg/kafka"
	"mini-tiktok/internal/repository"

	"github.com/segmentio/kafka-go"
)

const (
	hotRankLikeDelta    = 2.0
	hotRankUnlikeDelta  = -2.0
	hotRankCommentDelta = 5.0
)

// InteractionConsumer 异步消费互动事件：幂等去重 → MySQL 落库 → 刷新热度榜。
type InteractionConsumer struct {
	consumer *kafkapkg.Consumer
	favRepo  repository.FavoriteRepository
	interact *cache.InteractionCache
}

// NewInteractionConsumer 组装互动消费者（Reader + 落库 Repo + 热度/去重缓存）。
func NewInteractionConsumer(
	consumer *kafkapkg.Consumer,
	favRepo repository.FavoriteRepository,
	interact *cache.InteractionCache,
) *InteractionConsumer {
	return &InteractionConsumer{
		consumer: consumer,
		favRepo:  favRepo,
		interact: interact,
	}
}

// Run 阻塞拉取并处理消息，直到 ctx 取消；调用方负责 Close。
func (w *InteractionConsumer) Run(ctx context.Context) {
	if w == nil || w.consumer == nil {
		return
	}
	reader := w.consumer.Reader()
	if reader == nil {
		return
	}

	log.Printf("interaction consumer started")
	for {
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				log.Printf("interaction consumer stopped: %v", err)
				return
			}
			log.Printf("interaction fetch: %v", err)
			continue
		}

		if err := w.handle(ctx, msg); err != nil {
			log.Printf("interaction handle offset=%d: %v", msg.Offset, err)
			continue
		}
		if err := reader.CommitMessages(ctx, msg); err != nil {
			log.Printf("interaction commit offset=%d: %v", msg.Offset, err)
		}
	}
}

func (w *InteractionConsumer) handle(ctx context.Context, msg kafka.Message) error {
	var event dto.InteractionEvent
	if err := json.Unmarshal(msg.Value, &event); err != nil {
		log.Printf("interaction bad json: %v", err)
		return nil
	}
	if event.EventID == "" || event.VideoID == 0 {
		log.Printf("interaction skip invalid event: %+v", event)
		return nil
	}

	claimed, err := w.interact.TryClaimEvent(ctx, event.EventID)
	if err != nil {
		return err
	}
	if !claimed {
		return nil
	}

	if err := w.apply(ctx, event); err != nil {
		w.interact.ReleaseEvent(ctx, event.EventID)
		return err
	}
	return nil
}

func (w *InteractionConsumer) apply(ctx context.Context, event dto.InteractionEvent) error {
	switch event.EventType {
	case dto.EventTypeLike:
		if err := w.favRepo.Like(ctx, event.UserID, event.VideoID, event.AuthorID); err != nil {
			return err
		}
		return w.interact.IncrHotRank(ctx, event.VideoID, hotRankLikeDelta)
	case dto.EventTypeUnlike:
		if err := w.favRepo.Unlike(ctx, event.UserID, event.VideoID, event.AuthorID); err != nil {
			return err
		}
		return w.interact.IncrHotRank(ctx, event.VideoID, hotRankUnlikeDelta)
	case dto.EventTypeComment:
		// 评论事件暂只刷热度（+5）；评论本体仍由同步路径写库
		return w.interact.IncrHotRank(ctx, event.VideoID, hotRankCommentDelta)
	default:
		log.Printf("interaction unknown type=%s event_id=%s", event.EventType, event.EventID)
		return nil
	}
}

// Close 关闭底层 Kafka Reader。
func (w *InteractionConsumer) Close() error {
	if w == nil || w.consumer == nil {
		return nil
	}
	return w.consumer.Close()
}
