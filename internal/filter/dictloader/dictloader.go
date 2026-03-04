// Package dictloader 提供基于 etcd 的动态敏感词字典和黑名单加载。
//
// 设计原则:
//   - 启动时全量加载 etcd 中的敏感词和黑名单
//   - 通过 etcd Watch 监听变更，实时更新 matcher.Manager 和 blacklist.Manager
//   - 与具体的 matcher/blacklist 实现解耦，通过回调函数通知上层
//   - 优雅关闭: 通过 context 取消 Watch 协程
//
// etcd 存储格式:
//
//	敏感词: /kaho/filter/dict/{word}     → ""  （key 本身就是敏感词，value 可忽略）
//	黑名单: /kaho/filter/blacklist/user/{uid}  → ""
//	        /kaho/filter/blacklist/ip/{ip}      → ""
//
// 使用方式:
//
//	loader, err := dictloader.New(cfg, matcherMgr, blacklistMgr)
//	if err != nil { ... }
//	defer loader.Close()
//
//	// 全量加载 + 启动 Watch
//	if err := loader.LoadAndWatch(ctx); err != nil { ... }
package dictloader

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"

	"github.com/yurin-kami/Kaho-Stream/internal/filter/blacklist"
	"github.com/yurin-kami/Kaho-Stream/internal/filter/matcher"
	"github.com/yurin-kami/Kaho-Stream/pkg/config"
)

// Loader 从 etcd 加载敏感词字典和黑名单，并通过 Watch 实时更新。
type Loader struct {
	client       *clientv3.Client
	cfg          *config.EtcdConfig
	matcherMgr   *matcher.Manager
	blacklistMgr *blacklist.Manager
	cancel       context.CancelFunc // 用于停止 Watch 协程
}

// New 创建 etcd 词典加载器。
func New(cfg *config.EtcdConfig, matcherMgr *matcher.Manager, blacklistMgr *blacklist.Manager) (*Loader, error) {
	if cfg == nil {
		return nil, fmt.Errorf("dictloader: etcd 配置不能为 nil")
	}
	if len(cfg.Endpoints) == 0 {
		return nil, fmt.Errorf("dictloader: etcd endpoints 不能为空")
	}

	client, err := clientv3.New(clientv3.Config{
		Endpoints:   cfg.Endpoints,
		Username:    cfg.Username,
		Password:    cfg.Password,
		DialTimeout: 5 * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("dictloader: 连接 etcd 失败: %w", err)
	}

	slog.Info("dictloader: etcd 连接已建立",
		slog.Any("endpoints", cfg.Endpoints),
		slog.String("dict_prefix", cfg.DictPrefix),
		slog.String("blacklist_prefix", cfg.BlacklistPrefix),
	)

	return &Loader{
		client:       client,
		cfg:          cfg,
		matcherMgr:   matcherMgr,
		blacklistMgr: blacklistMgr,
	}, nil
}

// LoadAndWatch 全量加载敏感词和黑名单，然后启动 Watch 协程监听变更。
// 该方法为非阻塞操作（Watch 在 goroutine 中运行）。
func (l *Loader) LoadAndWatch(ctx context.Context) error {
	// 1. 全量加载敏感词
	if err := l.loadDict(ctx); err != nil {
		return fmt.Errorf("dictloader: 全量加载敏感词失败: %w", err)
	}

	// 2. 全量加载黑名单
	if err := l.loadBlacklist(ctx); err != nil {
		return fmt.Errorf("dictloader: 全量加载黑名单失败: %w", err)
	}

	// 3. 启动 Watch 协程
	watchCtx, cancel := context.WithCancel(ctx)
	l.cancel = cancel

	go l.watchDict(watchCtx)
	go l.watchBlacklist(watchCtx)

	slog.Info("dictloader: Watch 协程已启动")
	return nil
}

// Close 关闭 etcd 连接和 Watch 协程。
func (l *Loader) Close() error {
	if l.cancel != nil {
		l.cancel()
	}
	if l.client != nil {
		slog.Info("dictloader: 关闭 etcd 连接")
		return l.client.Close()
	}
	return nil
}

// ============================================================
// 敏感词字典 — 全量加载 + Watch
// ============================================================

// loadDict 从 etcd 全量加载敏感词并更新 matcher。
func (l *Loader) loadDict(ctx context.Context) error {
	resp, err := l.client.Get(ctx, l.cfg.DictPrefix, clientv3.WithPrefix())
	if err != nil {
		return fmt.Errorf("获取敏感词列表失败: %w", err)
	}

	patterns := make([]string, 0, len(resp.Kvs))
	for _, kv := range resp.Kvs {
		word := strings.TrimPrefix(string(kv.Key), l.cfg.DictPrefix)
		if word != "" {
			patterns = append(patterns, word)
		}
	}

	l.matcherMgr.Update(patterns)
	slog.Info("dictloader: 敏感词全量加载完成",
		slog.Int("count", len(patterns)),
	)
	return nil
}

// watchDict Watch etcd 敏感词前缀变更，增量或全量更新 matcher。
func (l *Loader) watchDict(ctx context.Context) {
	slog.Info("dictloader: 开始 Watch 敏感词变更",
		slog.String("prefix", l.cfg.DictPrefix),
	)

	watchChan := l.client.Watch(ctx, l.cfg.DictPrefix, clientv3.WithPrefix())
	for {
		select {
		case <-ctx.Done():
			slog.Info("dictloader: 敏感词 Watch 已停止")
			return
		case resp, ok := <-watchChan:
			if !ok {
				slog.Warn("dictloader: 敏感词 Watch 通道已关闭，尝试重连...")
				// 短暂等待后重连
				time.Sleep(time.Second)
				watchChan = l.client.Watch(ctx, l.cfg.DictPrefix, clientv3.WithPrefix())
				continue
			}
			if resp.Err() != nil {
				slog.Error("dictloader: 敏感词 Watch 错误",
					slog.String("error", resp.Err().Error()),
				)
				continue
			}

			// 任何变更都触发全量重建（Aho-Corasick 不支持增量更新）
			if len(resp.Events) > 0 {
				slog.Info("dictloader: 检测到敏感词变更，重建 AC 自动机",
					slog.Int("event_count", len(resp.Events)),
				)
				if err := l.loadDict(ctx); err != nil {
					slog.Error("dictloader: 重建敏感词失败",
						slog.String("error", err.Error()),
					)
				}
			}
		}
	}
}

// ============================================================
// 黑名单 — 全量加载 + Watch
// ============================================================

// loadBlacklist 从 etcd 全量加载黑名单。
func (l *Loader) loadBlacklist(ctx context.Context) error {
	resp, err := l.client.Get(ctx, l.cfg.BlacklistPrefix, clientv3.WithPrefix())
	if err != nil {
		return fmt.Errorf("获取黑名单列表失败: %w", err)
	}

	keys := make([]string, 0, len(resp.Kvs))
	for _, kv := range resp.Kvs {
		keys = append(keys, string(kv.Key))
	}

	l.blacklistMgr.ReplaceAll(keys, l.cfg.BlacklistPrefix)
	slog.Info("dictloader: 黑名单全量加载完成",
		slog.Int("count", len(keys)),
	)
	return nil
}

// watchBlacklist Watch etcd 黑名单前缀变更，增量更新。
func (l *Loader) watchBlacklist(ctx context.Context) {
	slog.Info("dictloader: 开始 Watch 黑名单变更",
		slog.String("prefix", l.cfg.BlacklistPrefix),
	)

	watchChan := l.client.Watch(ctx, l.cfg.BlacklistPrefix, clientv3.WithPrefix())
	for {
		select {
		case <-ctx.Done():
			slog.Info("dictloader: 黑名单 Watch 已停止")
			return
		case resp, ok := <-watchChan:
			if !ok {
				slog.Warn("dictloader: 黑名单 Watch 通道已关闭，尝试重连...")
				time.Sleep(time.Second)
				watchChan = l.client.Watch(ctx, l.cfg.BlacklistPrefix, clientv3.WithPrefix())
				continue
			}
			if resp.Err() != nil {
				slog.Error("dictloader: 黑名单 Watch 错误",
					slog.String("error", resp.Err().Error()),
				)
				continue
			}

			// 黑名单支持增量更新
			for _, ev := range resp.Events {
				key := strings.TrimPrefix(string(ev.Kv.Key), l.cfg.BlacklistPrefix)
				switch ev.Type {
				case clientv3.EventTypePut:
					slog.Info("dictloader: 黑名单新增",
						slog.String("key", key),
					)
					l.blacklistMgr.AddByKey(key)
				case clientv3.EventTypeDelete:
					slog.Info("dictloader: 黑名单移除",
						slog.String("key", key),
					)
					l.blacklistMgr.RemoveByKey(key)
				}
			}
		}
	}
}

// Client 返回底层 etcd 客户端（供测试或高级操作使用）。
func (l *Loader) Client() *clientv3.Client {
	return l.client
}
