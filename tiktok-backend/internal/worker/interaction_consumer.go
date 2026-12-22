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

// InteractionConsumer 异步消费互动事件：幂等去重 → MySQL 落库。
// 热度榜已在点赞/评论写路径同步更新，此处不再 IncrHotRank，避免双计。
type InteractionConsumer struct {
	consumer *kafkapkg.Consumer
	favRepo  repository.FavoriteRepository
	interact *cache.InteractionCache
}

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
		// 1. 拉取一条（ctx 取消则退出）
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				log.Printf("interaction consumer stopped: %v", err)
				return
			}
			log.Printf("interaction fetch: %v", err)
			continue
		}

		// 2. 处理失败不 Commit，等 Kafka 重投；成功才提交 offset
		if err := w.handle(ctx, msg); err != nil {
			log.Printf("interaction handle offset=%d: %v", msg.Offset, err)
			continue
		}
		if err := reader.CommitMessages(ctx, msg); err != nil {
			log.Printf("interaction commit offset=%d: %v", msg.Offset, err)
		}
	}
}

// handle 解析事件、幂等抢占后执行落库。
func (w *InteractionConsumer) handle(ctx context.Context, msg kafka.Message) error {
	// 1. 反序列化；坏 JSON 直接跳过并让上层 Commit，避免毒丸堵分区
	var event dto.InteractionEvent
	if err := json.Unmarshal(msg.Value, &event); err != nil {
		log.Printf("interaction bad json: %v", err)
		return nil
	}
	if event.EventID == "" || event.VideoID == 0 {
		log.Printf("interaction skip invalid event: %+v", event)
		return nil
	}

	// 2. SetNX 去重：已处理过则静默成功
	claimed, err := w.interact.TryClaimEvent(ctx, event.EventID)
	if err != nil {
		return err
	}
	if !claimed {
		return nil
	}

	// 3. 落库；失败则释放 dedup，允许重投
	if err := w.apply(ctx, event); err != nil {
		w.interact.ReleaseEvent(ctx, event.EventID)
		return err
	}
	return nil
}

// apply 按事件类型同步 MySQL（热度已在写路径更新）。
func (w *InteractionConsumer) apply(ctx context.Context, event dto.InteractionEvent) error {
	switch event.EventType {
	case dto.EventTypeLike:
		return w.favRepo.Like(ctx, event.UserID, event.VideoID, event.AuthorID)
	case dto.EventTypeUnlike:
		return w.favRepo.Unlike(ctx, event.UserID, event.VideoID, event.AuthorID)
	case dto.EventTypeComment:
		// 历史消息：热度已改为写路径同步，这里幂等跳过
		return nil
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
