package repository

import (
	"crypto/tls"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"

	"github.com/redis/go-redis/v9"
)

// InitRedis 初始化 Redis 客户端
//
// 性能优化说明：
// 原实现使用 go-redis 默认配置，未设置连接池和超时参数：
// 1. 默认连接池大小可能不足以支撑高并发
// 2. 无超时控制可能导致慢操作阻塞
//
// 新实现支持可配置的连接池和超时参数：
// 1. PoolSize controls the base command pool; the cluster profile also hard caps it.
// 2. MinIdleConns: 保持最小空闲连接，减少冷启动延迟（默认 10）
// 3. DialTimeout/ReadTimeout/WriteTimeout: 精确控制各阶段超时
func InitRedis(cfg *config.Config) redis.UniversalClient {
	var client redis.UniversalClient
	if cfg.Redis.IsCluster() {
		client = redis.NewClusterClient(buildRedisClusterOptions(cfg))
	} else {
		client = redis.NewClient(buildRedisOptions(cfg))
	}
	if cfg.Server.EnableServerTiming {
		client.AddHook(serverTimingRedisHook{})
	}
	return client
}

// buildRedisOptions 构建 Redis 连接选项
// 从配置文件读取连接池和超时参数，支持生产环境调优
func buildRedisOptions(cfg *config.Config) *redis.Options {
	opts := &redis.Options{
		Addr:         cfg.Redis.Address(),
		Username:     cfg.Redis.Username,
		Password:     cfg.Redis.Password,
		DB:           cfg.Redis.DB,
		DialTimeout:  time.Duration(cfg.Redis.DialTimeoutSeconds) * time.Second,  // 建连超时
		ReadTimeout:  time.Duration(cfg.Redis.ReadTimeoutSeconds) * time.Second,  // 读取超时
		WriteTimeout: time.Duration(cfg.Redis.WriteTimeoutSeconds) * time.Second, // 写入超时
		PoolSize:     cfg.Redis.PoolSize,                                         // 连接池大小
		MinIdleConns: cfg.Redis.MinIdleConns,                                     // 最小空闲连接
	}

	if cfg.Redis.PoolTimeoutMilliseconds > 0 {
		opts.PoolTimeout = time.Duration(cfg.Redis.PoolTimeoutMilliseconds) * time.Millisecond
	}
	if cfg.Deployment.IsCluster() {
		// PoolSize alone is not a go-redis hard cap. Bound command sockets per
		// client/node (Pub/Sub maintenance connections are separate).
		opts.MaxActiveConns = cfg.Redis.PoolSize
		opts.MaxConcurrentDials = min(8, cfg.Redis.PoolSize)
		opts.ContextTimeoutEnabled = true
	}

	if cfg.Redis.EnableTLS {
		opts.TLSConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
			ServerName: cfg.Redis.Host,
		}
	}

	return opts
}

// Cluster reads stay on primaries: balances, admission, leases and token use must
// never observe a lagging replica. PoolSize and MinIdleConns apply per node.
func buildRedisClusterOptions(cfg *config.Config) *redis.ClusterOptions {
	base := buildRedisOptions(cfg)
	addresses := make([]string, len(cfg.Redis.ClusterAddrs))
	for i, address := range cfg.Redis.ClusterAddrs {
		addresses[i] = strings.TrimSpace(address)
	}
	options := &redis.ClusterOptions{
		Addrs: addresses, Username: base.Username, Password: base.Password,
		DialTimeout: base.DialTimeout, ReadTimeout: base.ReadTimeout,
		WriteTimeout: base.WriteTimeout, PoolSize: base.PoolSize,
		PoolTimeout: base.PoolTimeout, MaxActiveConns: base.MaxActiveConns, MaxConcurrentDials: base.MaxConcurrentDials,
		ContextTimeoutEnabled: base.ContextTimeoutEnabled, MinIdleConns: base.MinIdleConns, TLSConfig: base.TLSConfig,
		ReadOnly: false, RouteByLatency: false, RouteRandomly: false,
	}
	if options.TLSConfig != nil {
		// Let TLS derive ServerName from each discovered node's address.
		options.TLSConfig.ServerName = ""
	}
	return options
}
