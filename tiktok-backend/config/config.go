package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/spf13/viper"
)

var Conf Config

type Config struct {
	Server        ServerConfig        `mapstructure:"server"        validate:"required"`
	JWT           JWTConfig           `mapstructure:"jwt"           validate:"required"`
	Mysql         MysqlConfig         `mapstructure:"mysql"         validate:"required"`
	Redis         RedisConfig         `mapstructure:"redis"         validate:"required"`
	Kafka         KafkaConfig         `mapstructure:"kafka"         validate:"required"`
	Minio         MinioConfig         `mapstructure:"minio"         validate:"required"`
	Elasticsearch ElasticsearchConfig `mapstructure:"elasticsearch" validate:"required"`
}

type ServerConfig struct {
	Port string `mapstructure:"port" validate:"required"`
}

type JWTConfig struct {
	Secret string        `mapstructure:"secret" validate:"required,min=32"`
	TTL    time.Duration `mapstructure:"ttl" validate:"required,min=1s"`
}

type MysqlConfig struct {
	Host     string `mapstructure:"host"     validate:"required"`
	Port     int    `mapstructure:"port"     validate:"gt=0,lte=65535"`
	Username string `mapstructure:"username" validate:"required"`
	Password string `mapstructure:"password" validate:"required"`
	Database string `mapstructure:"database" validate:"required"`
}

type RedisConfig struct {
	Addr     string `mapstructure:"addr" validate:"required"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db" validate:"gte=0"`
}

type KafkaConfig struct {
	Brokers           []string `mapstructure:"brokers"              validate:"required,min=1,dive,required"`
	GroupID           string   `mapstructure:"group_id"             validate:"required"`
	InteractionTopic  string   `mapstructure:"interaction_topic"    validate:"required"`
	SearchSyncTopic   string   `mapstructure:"search_sync_topic"    validate:"required"`
	SearchSyncGroupID string   `mapstructure:"search_sync_group_id" validate:"required"`
}

// ElasticsearchConfig 搜索引擎；Addresses 形如 http://localhost:9200
type ElasticsearchConfig struct {
	Addresses []string `mapstructure:"addresses" validate:"required,min=1,dive,required"`
}

type MinioConfig struct {
	Endpoint       string `mapstructure:"endpoint"         validate:"required"`
	PublicEndpoint string `mapstructure:"public_endpoint"` // 可选；空则回落到 Endpoint（浏览器可访问的地址）
	AccessKey      string `mapstructure:"access_key"       validate:"required"`
	SecretKey      string `mapstructure:"secret_key"       validate:"required"`
	Bucket         string `mapstructure:"bucket"           validate:"required"`
	Region         string `mapstructure:"region"           validate:"required"`
	SSL            bool   `mapstructure:"ssl"`
}

// PublicHost 返回拼到 play_url/cover_url 上的对外地址。
func (m MinioConfig) PublicHost() string {
	if m.PublicEndpoint != "" {
		return m.PublicEndpoint
	}
	return m.Endpoint
}

// Init 加载并校验配置（支持 base 配置 + 环境覆盖 + 环境变量注入）
func Init(configDir string) error {
	v := viper.New() // 使用独立实例，避免全局状态污染单测

	// 1. 注册默认值（极其重要：只有注册了默认值的 key，Unmarshal 时才会去读对应的环境变量！）
	setDefaults(v)

	// 2. 加载基础配置文件 config.yaml
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(configDir)
	if err := v.ReadInConfig(); err != nil {
		return fmt.Errorf("read base config failed: %w", err)
	}

	// 3. 按 APP_ENV 合并环境专属配置（如 config.prod.yaml），不存在则跳过
	if env := os.Getenv("APP_ENV"); env != "" {
		v.SetConfigName("config." + env)
		// MergeInConfig 会将新文件里的字段覆盖合并到已有配置上
		_ = v.MergeInConfig()
	}

	// 4. 开启环境变量覆盖（例如 TIKTOK_MYSQL_PASSWORD 覆盖 mysql.password）
	v.SetEnvPrefix("TIKTOK")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	// 5. 解析到结构体
	if err := v.Unmarshal(&Conf); err != nil {
		return fmt.Errorf("unmarshal config failed: %w", err)
	}

	// 6. 结构体字段校验（Fail-Fast 原则：配置错直接拒绝启动）
	validate := validator.New()
	if err := validate.Struct(&Conf); err != nil {
		return fmt.Errorf("config validation failed: %w", err)
	}

	return nil
}

func setDefaults(v *viper.Viper) {
	// 默认值只填写会阻塞启动的
	v.SetDefault("server.port", "8080")
	v.SetDefault("jwt.secret", "mini-tiktok-dev-secret-change-me")
	v.SetDefault("jwt.ttl", 10*time.Minute)

	v.SetDefault("mysql.host", "localhost")
	v.SetDefault("mysql.port", 3306)
	v.SetDefault("mysql.database", "tiktok_mvp")

	v.SetDefault("redis.addr", "localhost:6379")
	v.SetDefault("redis.password", "")
	v.SetDefault("redis.db", 0)

	v.SetDefault("kafka.brokers", []string{"localhost:9094"})
	v.SetDefault("kafka.group_id", "tiktok-interaction")
	v.SetDefault("kafka.interaction_topic", "tiktok.interaction")
	v.SetDefault("kafka.search_sync_topic", "tiktok.search.sync")
	v.SetDefault("kafka.search_sync_group_id", "tiktok-search-sync")

	v.SetDefault("elasticsearch.addresses", []string{"http://localhost:9200"})

	v.SetDefault("minio.endpoint", "localhost:9000")
	v.SetDefault("minio.public_endpoint", "")
	v.SetDefault("minio.access_key", "admin")
	v.SetDefault("minio.secret_key", "abcd1234")
	v.SetDefault("minio.bucket", "tiktok-mvp")
	v.SetDefault("minio.region", "us-east-1")
	v.SetDefault("minio.ssl", false)
}

func (m *MysqlConfig) DSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		m.Username, m.Password, m.Host, m.Port, m.Database)
}
