package worker

import (
	"context"
	"encoding/json"
	"errors"
	"log"

	"mini-tiktok/internal/cache"
	"mini-tiktok/internal/dto"
	kafkapkg "mini-tiktok/internal/pkg/kafka"
	"mini-tiktok/internal/search"

	"github.com/segmentio/kafka-go"
)

// SearchSyncConsumer 消费搜索同步事件，幂等 Upsert 到 ES。
type SearchSyncConsumer struct {
	consumer *kafkapkg.Consumer
	indexer  search.Indexer
	interact *cache.InteractionCache // 复用 EventID SetNX 去重
}

func NewSearchSyncConsumer(
	consumer *kafkapkg.Consumer,
	indexer search.Indexer,
	interact *cache.InteractionCache,
) *SearchSyncConsumer {
	return &SearchSyncConsumer{
		consumer: consumer,
		indexer:  indexer,
		interact: interact,
	}
}

// Run 阻塞拉取并处理消息，直到 ctx 取消。
func (w *SearchSyncConsumer) Run(ctx context.Context) {
	if w == nil || w.consumer == nil {
		return
	}
	reader := w.consumer.Reader()
	if reader == nil {
		return
	}

	log.Printf("search sync consumer started")
	for {
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				log.Printf("search sync consumer stopped: %v", err)
				return
			}
			log.Printf("search sync fetch: %v", err)
			continue
		}

		// handle 失败不 Commit，等 Kafka 重投；成功（含「故意跳过」的 nil）才提交 offset
		if err := w.handle(ctx, msg); err != nil {
			log.Printf("search sync handle offset=%d: %v", msg.Offset, err)
			continue
		}
		if err := reader.CommitMessages(ctx, msg); err != nil {
			log.Printf("search sync commit offset=%d: %v", msg.Offset, err)
		}
	}
}

// handle：return nil = 本条处理完毕（含毒丸/已处理），上层 Commit；return err = 可重试失败，不 Commit。
func (w *SearchSyncConsumer) handle(ctx context.Context, msg kafka.Message) error {
	var event dto.SearchSyncEvent
	// 坏 JSON / 缺字段：重试无意义，返回 nil 让上层 Commit，避免毒丸堵分区
	if err := json.Unmarshal(msg.Value, &event); err != nil {
		log.Printf("search sync bad json: %v", err)
		return nil
	}
	if event.EventID == "" || event.DocType == "" {
		log.Printf("search sync skip invalid event: %+v", event)
		return nil
	}

	// SetNX 去重：Redis 瞬时失败要重试；已抢占过则静默成功
	claimed, err := w.interact.TryClaimEvent(ctx, event.EventID)
	if err != nil {
		return err
	}
	if !claimed {
		return nil
	}

	// ES 写入失败：释放 dedup 后返回 err，允许重投再处理
	if err := w.apply(ctx, event); err != nil {
		w.interact.ReleaseEvent(ctx, event.EventID)
		return err
	}
	return nil
}

func (w *SearchSyncConsumer) apply(ctx context.Context, event dto.SearchSyncEvent) error {
	// 未知 op / 缺 ID / 未知类型：不可恢复，nil 跳过并 Commit
	if event.Op != "" && event.Op != dto.SearchOpUpsert {
		log.Printf("search sync skip op=%s event_id=%s", event.Op, event.EventID)
		return nil
	}
	switch event.DocType {
	case dto.SearchDocUser:
		if event.UserID == 0 {
			log.Printf("search sync skip user without id event_id=%s", event.EventID)
			return nil
		}
		return w.indexer.IndexUser(ctx, search.UserDoc{
			ID:       event.UserID,
			Username: event.Username,
			Avatar:   event.Avatar,
		})
	case dto.SearchDocVideo:
		if event.VideoID == 0 {
			log.Printf("search sync skip video without id event_id=%s", event.EventID)
			return nil
		}
		return w.indexer.IndexVideo(ctx, search.VideoDoc{
			ID:             event.VideoID,
			Title:          event.Title,
			AuthorID:       event.AuthorID,
			AuthorUsername: event.AuthorUsername,
		})
	default:
		log.Printf("search sync unknown doc_type=%s event_id=%s", event.DocType, event.EventID)
		return nil
	}
}

func (w *SearchSyncConsumer) Close() error {
	if w == nil || w.consumer == nil {
		return nil
	}
	return w.consumer.Close()
}
