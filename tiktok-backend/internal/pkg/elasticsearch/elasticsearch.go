package elasticsearch

import (
	"context"
	"fmt"
	"strings"

	"mini-tiktok/config"

	"github.com/elastic/go-elasticsearch/v8"
)

// Init 按配置创建 Typed 客户端，并 Info 验活（启动期 Fail-Fast）。
func Init(ctx context.Context, cfg config.ElasticsearchConfig) (*elasticsearch.TypedClient, error) {
	es, err := elasticsearch.NewTypedClient(elasticsearch.Config{
		Addresses: cfg.Addresses,
	})
	if err != nil {
		return nil, fmt.Errorf("create elasticsearch client: %w", err)
	}

	ok, err := es.Info().IsSuccess(ctx)
	if err != nil {
		return nil, fmt.Errorf("elasticsearch ping %s failed: %w", strings.Join(cfg.Addresses, ","), err)
	}
	if !ok {
		return nil, fmt.Errorf("elasticsearch ping %s failed: not ready", strings.Join(cfg.Addresses, ","))
	}
	return es, nil
}
