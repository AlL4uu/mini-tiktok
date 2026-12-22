package kafka

import (
	"github.com/segmentio/kafka-go"
)

// Consumer 对 kafka-go Reader 的薄封装，供异步落库消费者使用。
type Consumer struct {
	reader *kafka.Reader
}

// NewConsumer 按 brokers/topic/groupID 创建消费组 Reader。
func NewConsumer(brokers []string, topic, groupID string) *Consumer {
	return &Consumer{
		reader: kafka.NewReader(kafka.ReaderConfig{
			Brokers:        brokers,
			Topic:          topic,
			GroupID:        groupID,
			MinBytes:       1,
			MaxBytes:       10e6,
			CommitInterval: 0, // 业务 Fetch 后显式 Commit，配合 EventID 幂等
			StartOffset:    kafka.FirstOffset,
		}),
	}
}

// Reader 暴露底层 Reader，供消费循环 Fetch/Commit。
func (c *Consumer) Reader() *kafka.Reader {
	if c == nil {
		return nil
	}
	return c.reader
}

// Close 优雅关闭消费连接。
func (c *Consumer) Close() error {
	if c == nil || c.reader == nil {
		return nil
	}
	return c.reader.Close()
}
