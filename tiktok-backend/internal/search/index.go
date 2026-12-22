package search

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/go-elasticsearch/v8/typedapi/types"
	"github.com/elastic/go-elasticsearch/v8/typedapi/types/enums/operator"
	"github.com/elastic/go-elasticsearch/v8/typedapi/types/enums/refresh"
)

const (
	UsersIndex  = "tiktok_users"  // 用户搜索索引名
	VideosIndex = "tiktok_videos" // 视频搜索索引名
	DefaultSize = 10              // 默认每页条数
	MaxSize     = 50              // 单页上限
)

// 单节点开发：0 replica。
// text 字段用 IK：索引 ik_max_word（细切提高召回），搜索 ik_smart（粗切提高精度）。
// avatar index:false —— 只随文档存储，不建倒排（不会按头像 URL 搜）。
// 改 analyzer 后旧索引不会自动升级：本地需删 tiktok_users / tiktok_videos 后重启灌库。
const (
	usersMapping = `{
	"settings": {
	  "number_of_shards": 1,
	  "number_of_replicas": 0
	},
	"mappings": {
	  "properties": {
		"id": { "type": "long" },
		"username": {
		  "type": "text",
		  "analyzer": "ik_max_word",
		  "search_analyzer": "ik_smart"
		},
		"avatar": { "type": "keyword", "index": false }
	  }
	}
  }`

	videosMapping = `{
	"settings": {
	  "number_of_shards": 1,
	  "number_of_replicas": 0
	},
	"mappings": {
	  "properties": {
		"id": { "type": "long" },
		"title": {
		  "type": "text",
		  "analyzer": "ik_max_word",
		  "search_analyzer": "ik_smart"
		},
		"author_id": { "type": "long" },
		"author_username": {
		  "type": "text",
		  "analyzer": "ik_max_word",
		  "search_analyzer": "ik_smart"
		}
	  }
	}
  }`
)

// UserDoc 用户搜索文档（只存可检索字段；头像不参与分词，仅回显用）。
type UserDoc struct {
	ID       uint64 `json:"id"`
	Username string `json:"username"`
	Avatar   string `json:"avatar"`
}

// VideoDoc 视频搜索文档（标题 + 作者名可搜；详情仍回源 MySQL/缓存）。
type VideoDoc struct {
	ID             uint64 `json:"id"`
	Title          string `json:"title"`
	AuthorID       uint64 `json:"author_id"`
	AuthorUsername string `json:"author_username"`
}

// Indexer 搜索索引能力，
// ES 只负责「关键词 → ID」；完整 User/Video DTO 由上层回源组装。
type Indexer interface {
	// 建索引
	EnsureIndices(ctx context.Context) error

	// 写文档：Index 同 ID 即全量覆盖（创建+修改）；Delete 从索引移除
	IndexUser(ctx context.Context, doc UserDoc) error
	IndexVideo(ctx context.Context, doc VideoDoc) error

	DeleteUser(ctx context.Context, userID uint64) error
	DeleteVideo(ctx context.Context, videoID uint64) error

	// 查找（from/size 分页；视频附带 title 高亮片段）
	SearchUserIDs(ctx context.Context, keyword string, from, size int) ([]uint64, error)
	SearchVideoHits(ctx context.Context, keyword string, from, size int) (ids []uint64, titleHL map[uint64]string, err error)

	// 统计
	CountUsers(ctx context.Context) (int64, error)
	CountVideos(ctx context.Context) (int64, error)
}

type indexer struct {
	es *elasticsearch.TypedClient
}

func NewIndexer(es *elasticsearch.TypedClient) Indexer {
	return &indexer{es: es}
}

// ======================================================== 1. 建索引 ========================================================

// EnsureIndices 启动时调用：确保用户/视频两个索引都存在（已有则跳过）。
func (i *indexer) EnsureIndices(ctx context.Context) error {
	if err := i.ensureIndex(ctx, UsersIndex, usersMapping); err != nil {
		return err
	}
	return i.ensureIndex(ctx, VideosIndex, videosMapping)
}

// ensureIndex 不存在则按 mapping 创建；已存在直接返回。
func (i *indexer) ensureIndex(ctx context.Context, name, mapping string) error {
	// Exists：true=已有，false=没有（404 不算错误）
	exists, err := i.es.Indices.Exists(name).IsSuccess(ctx)
	if err != nil {
		return fmt.Errorf("exists index %s: %w", name, err)
	}
	if exists {
		return nil
	}

	// 不存在则创建；多实例抢建时 already_exists 视为成功
	_, err = i.es.Indices.Create(name).
		Raw(strings.NewReader(mapping)).
		Do(ctx)
	if err != nil {
		// 并发安全兜底：当同时启动多个实例（如 K8s 多 Pod 部署）时，可能同时判断出索引不存在并并发执行 Indices.Create。
		// 后执行的节点会收到 ES 报出的 resource_already_exists_exception，这里专门捕获并忽略该错误，保证幂等性。
		var esErr *types.ElasticsearchError
		if errors.As(err, &esErr) && esErr.ErrorCause.Type == "resource_already_exists_exception" {
			return nil
		}
		return fmt.Errorf("create index %s: %w", name, err)
	}
	return nil
}

// ======================================================== 2. 写文档（创建 / 覆盖更新 / 删除）========================================================

// IndexUser 按用户 ID 写入或全量覆盖（注册=创建；改昵称/头像再调一次=修改）。
func (i *indexer) IndexUser(ctx context.Context, doc UserDoc) error {
	return i.indexDoc(ctx, UsersIndex, doc.ID, doc)
}

// IndexVideo 按视频 ID 写入或全量覆盖（投稿=创建；改标题再调一次=修改）。
func (i *indexer) IndexVideo(ctx context.Context, doc VideoDoc) error {
	return i.indexDoc(ctx, VideosIndex, doc.ID, doc)
}

// indexDoc 把文档写入指定索引；
// 同 Id 再写一次即覆盖（ES Index API = upsert）。
func (i *indexer) indexDoc(ctx context.Context, index string, id uint64, doc any) error {
	// Refresh=true：写入后立刻可搜（开发友好；量上来再改异步 refresh）
	_, err := i.es.Index(index).
		Id(strconv.FormatUint(id, 10)).
		Document(doc).
		// 近实时控制
		Refresh(refresh.True).
		Do(ctx)
	if err != nil {
		return fmt.Errorf("index %s/%d: %w", index, id, err)
	}
	return nil
}

// DeleteUser 从用户索引删除文档；文档不存在（404）视为成功。
func (i *indexer) DeleteUser(ctx context.Context, userID uint64) error {
	return i.deleteDoc(ctx, UsersIndex, userID)
}

// DeleteVideo 从视频索引删除文档；文档不存在（404）视为成功。
func (i *indexer) DeleteVideo(ctx context.Context, videoID uint64) error {
	return i.deleteDoc(ctx, VideosIndex, videoID)
}

// deleteDoc 按 Id 删文档（幂等）。
// IsSuccess 语义：2xx → true,nil；404（本来就没有）→ false,nil；其它 → false,err。
// 因此 MQ 重放「删已删文档」不会报错。
func (i *indexer) deleteDoc(ctx context.Context, index string, id uint64) error {
	_, err := i.es.Delete(index, strconv.FormatUint(id, 10)).
		Refresh(refresh.True).
		IsSuccess(ctx)
	if err != nil {
		return fmt.Errorf("delete %s/%d: %w", index, id, err)
	}
	return nil
}

// ======================================================== 3. 查找 ========================================================

// ClampSize 规范化分页 size：默认 DefaultSize，上限 MaxSize。
func ClampSize(size int) int {
	if size <= 0 {
		return DefaultSize
	}
	if size > MaxSize {
		return MaxSize
	}
	return size
}

// PageToFrom 将 1-based page 转为 ES from；page<1 按 1 处理。
func PageToFrom(page, size int) int {
	if page < 1 {
		page = 1
	}
	return (page - 1) * size
}

// SearchUserIDs 按用户名匹配，返回命中的用户 ID 列表。
func (i *indexer) SearchUserIDs(ctx context.Context, keyword string, from, size int) ([]uint64, error) {
	op := operator.And
	size = ClampSize(size)
	if from < 0 {
		from = 0
	}
	res, err := i.es.Search().
		Index(UsersIndex).
		Query(&types.Query{
			Match: map[string]types.MatchQuery{
				"username": {
					Query:    keyword,
					Operator: &op,
				},
			},
		}).
		From(from).
		Size(size).
		Source_(false).
		Do(ctx)
	if err != nil {
		return nil, fmt.Errorf("search %s: %w", UsersIndex, err)
	}
	return collectHitIDs(res.Hits.Hits), nil
}

// SearchVideoHits 按标题（加权）与作者名匹配；返回 ID 与 title 高亮（无高亮则 map 无该 key）。
func (i *indexer) SearchVideoHits(ctx context.Context, keyword string, from, size int) ([]uint64, map[uint64]string, error) {
	op := operator.And
	size = ClampSize(size)
	if from < 0 {
		from = 0
	}
	numFrags := 1
	fragSize := 200
	res, err := i.es.Search().
		Index(VideosIndex).
		Query(&types.Query{
			MultiMatch: &types.MultiMatchQuery{
				Query:    keyword,
				Fields:   []string{"title^2", "author_username"},
				Operator: &op,
			},
		}).
		Highlight(&types.Highlight{
			Fields: map[string]types.HighlightField{
				"title": {},
			},
			PreTags:           []string{"<em>"},
			PostTags:          []string{"</em>"},
			NumberOfFragments: &numFrags,
			FragmentSize:      &fragSize,
		}).
		From(from).
		Size(size).
		Source_(false).
		Do(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("search %s: %w", VideosIndex, err)
	}

	ids := make([]uint64, 0, len(res.Hits.Hits))
	titleHL := make(map[uint64]string, len(res.Hits.Hits))
	for _, hit := range res.Hits.Hits {
		if hit.Id_ == nil {
			continue
		}
		id, err := strconv.ParseUint(*hit.Id_, 10, 64)
		if err != nil {
			continue
		}
		ids = append(ids, id)
		if frags, ok := hit.Highlight["title"]; ok && len(frags) > 0 {
			titleHL[id] = strings.Join(frags, "…")
		}
	}
	return ids, titleHL, nil
}

func collectHitIDs(hits []types.Hit) []uint64 {
	ids := make([]uint64, 0, len(hits))
	for _, hit := range hits {
		if hit.Id_ == nil {
			continue
		}
		id, err := strconv.ParseUint(*hit.Id_, 10, 64)
		if err != nil {
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

// ======================================================== 4. 统计 ========================================================

// CountUsers 返回用户索引文档数（冷启动判断「是否需要从 MySQL 灌库」）。
func (i *indexer) CountUsers(ctx context.Context) (int64, error) {
	return i.count(ctx, UsersIndex)
}

// CountVideos 返回视频索引文档数。
func (i *indexer) CountVideos(ctx context.Context) (int64, error) {
	return i.count(ctx, VideosIndex)
}

// count 调用 ES Count API。
func (i *indexer) count(ctx context.Context, index string) (int64, error) {
	res, err := i.es.Count().Index(index).Do(ctx)
	if err != nil {
		return 0, fmt.Errorf("count %s: %w", index, err)
	}
	return res.Count, nil
}
