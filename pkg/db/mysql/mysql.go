// Package mysql 提供基于 GORM 的 MySQL 客户端封装。
//
// 设计原则:
//   - 从 config.MySQLConfig 一步初始化
//   - 内置 slog 日志适配器，SQL 日志统一输出到 slog
//   - 暴露底层 *gorm.DB 供业务灵活使用
//   - 提供 Close 方法用于优雅关闭连接池
//
// 使用方式:
//
//	cfg, _ := config.Load[config.GatewayConfig]("configs/gateway.yaml")
//	db, err := mysql.New(&cfg.MySQL)
//	defer db.Close()
//	db.DB().Create(&model.User{...})
package mysql

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	mysqldriver "gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/yurin-kami/Kaho-Stream/pkg/config"
)

// defaultConnectTimeout 连接超时时间。
const defaultConnectTimeout = 10 * time.Second

// MySQL 封装 GORM 客户端，提供初始化和生命周期管理。
type MySQL struct {
	db *gorm.DB
}

// New 根据配置创建 GORM MySQL 客户端。
// 初始化时验证连接可用性。
func New(cfg *config.MySQLConfig) (*MySQL, error) {
	if cfg == nil {
		return nil, fmt.Errorf("mysql: 配置不能为 nil")
	}
	if cfg.DSN == "" {
		return nil, fmt.Errorf("mysql: DSN 不能为空")
	}

	db, err := gorm.Open(mysqldriver.Open(cfg.DSN), &gorm.Config{
		Logger: newSlogAdapter(),
	})
	if err != nil {
		return nil, fmt.Errorf("mysql: 连接失败: %w", err)
	}

	// 配置连接池
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("mysql: 获取底层连接池失败: %w", err)
	}

	if cfg.MaxOpenConns > 0 {
		sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	}
	if cfg.MaxIdleConns > 0 {
		sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	}
	if cfg.ConnMaxLifetimeSec > 0 {
		sqlDB.SetConnMaxLifetime(time.Duration(cfg.ConnMaxLifetimeSec) * time.Second)
	}

	// Ping 验证连通性
	ctx, cancel := context.WithTimeout(context.Background(), defaultConnectTimeout)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("mysql: Ping 失败: %w", err)
	}

	slog.Info("mysql: 连接已建立")

	return &MySQL{db: db}, nil
}

// DB 返回底层 *gorm.DB，供业务代码使用 GORM API。
func (m *MySQL) DB() *gorm.DB {
	return m.db
}

// Close 关闭 MySQL 连接池。
func (m *MySQL) Close() error {
	if m.db != nil {
		sqlDB, err := m.db.DB()
		if err != nil {
			return err
		}
		slog.Info("mysql: 关闭连接池")
		return sqlDB.Close()
	}
	return nil
}

// Ping 执行一次健康检查。
func (m *MySQL) Ping(ctx context.Context) error {
	sqlDB, err := m.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

// ============================================================
// slog 日志适配器
// ============================================================

// slogAdapter 将 GORM 日志重定向到 slog。
type slogAdapter struct{}

func newSlogAdapter() logger.Interface {
	return &slogAdapter{}
}

func (s *slogAdapter) LogMode(_ logger.LogLevel) logger.Interface { return s }

func (s *slogAdapter) Info(_ context.Context, msg string, data ...any) {
	slog.Info(fmt.Sprintf("gorm: "+msg, data...))
}

func (s *slogAdapter) Warn(_ context.Context, msg string, data ...any) {
	slog.Warn(fmt.Sprintf("gorm: "+msg, data...))
}

func (s *slogAdapter) Error(_ context.Context, msg string, data ...any) {
	slog.Error(fmt.Sprintf("gorm: "+msg, data...))
}

func (s *slogAdapter) Trace(_ context.Context, begin time.Time, fc func() (sql string, rowsAffected int64), err error) {
	elapsed := time.Since(begin)
	sql, rows := fc()

	if err != nil {
		slog.Error("gorm: SQL 执行失败",
			slog.String("sql", sql),
			slog.Int64("rows", rows),
			slog.Duration("elapsed", elapsed),
			slog.String("error", err.Error()),
		)
		return
	}

	// 慢查询阈值: 200ms
	if elapsed > 200*time.Millisecond {
		slog.Warn("gorm: 慢查询",
			slog.String("sql", sql),
			slog.Int64("rows", rows),
			slog.Duration("elapsed", elapsed),
		)
		return
	}

	slog.Debug("gorm: SQL",
		slog.String("sql", sql),
		slog.Int64("rows", rows),
		slog.Duration("elapsed", elapsed),
	)
}
