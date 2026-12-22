package kafka

import (
	"context"
	"fmt"
	"time"

	"github.com/segmentio/kafka-go"
)

// Producer 对 kafka-go Writer 的薄封装；按 key Hash 分区以保证同 key 有序。
type Producer struct {
	writer *kafka.Writer
}

// NewProducer 用给定 brokers 创建 Writer。
func NewProducer(brokers []string) *Producer {
	return &Producer{
		writer: &kafka.Writer{
			Addr:         kafka.TCP(brokers...),
			Balancer:     &kafka.Hash{},
			RequiredAcks: kafka.RequireOne,
			Async:        false,
		},
	}
}

// Publish 向指定 topic 发送一条消息；相同 key 会落到同一 Partition。
func (p *Producer) Publish(ctx context.Context, topic string, key, value []byte) error {
	if p == nil || p.writer == nil {
		return fmt.Errorf("kafka producer is nil")
	}
	if topic == "" {
		return fmt.Errorf("kafka topic is required")
	}

	err := p.writer.WriteMessages(ctx, kafka.Message{
		Topic: topic,
		Key:   key,
		Value: value,
		Time:  time.Now(),
	})
	if err != nil {
		return fmt.Errorf("kafka publish topic=%s: %w", topic, err)
	}
	return nil
}

// Close 刷新缓冲并关闭底层连接。
func (p *Producer) Close() error {
	if p == nil || p.writer == nil {
		return nil
	}
	return p.writer.Close()
}
