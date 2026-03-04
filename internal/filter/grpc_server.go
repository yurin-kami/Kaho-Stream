package filter

import (
	"context"
	"log/slog"

	pb "github.com/yurin-kami/Kaho-Stream/api/proto/gen"
)

// ============================================================
// gRPC FilterService 实现
// ============================================================

// GRPCServer 实现 proto 中定义的 FilterService gRPC 接口。
// 嵌入 UnimplementedFilterServiceServer 以保持前向兼容。
type GRPCServer struct {
	pb.UnimplementedFilterServiceServer
	svc *Service
}

// NewGRPCServer 创建 gRPC 过滤服务实现。
func NewGRPCServer(svc *Service) *GRPCServer {
	return &GRPCServer{svc: svc}
}

// FilterDanmaku 对弹幕进行敏感词过滤（gRPC 接口）。
// 将 proto 消息转换为内部格式，调用 Service.Filter，再转换回 proto 响应。
func (g *GRPCServer) FilterDanmaku(_ context.Context, req *pb.FilterDanmakuRequest) (*pb.FilterDanmakuResponse, error) {
	if req.Danmaku == nil {
		return &pb.FilterDanmakuResponse{
			IsBlocked: false,
			Reason:    "请求弹幕为空",
		}, nil
	}

	// proto → 内部格式
	danmaku := &DanmakuMessage{
		ID:        req.Danmaku.Id,
		VideoID:   req.Danmaku.VideoId,
		UserID:    req.Danmaku.UserId,
		Content:   req.Danmaku.Content,
		PlayTime:  req.Danmaku.PlayTime,
		Color:     req.Danmaku.Color,
		Mode:      int32(req.Danmaku.Mode),
		CreatedAt: req.Danmaku.CreatedAt,
	}

	// 执行过滤
	result := g.svc.Filter(danmaku)

	// 内部格式 → proto
	resp := &pb.FilterDanmakuResponse{
		IsBlocked: result.IsBlocked,
		Reason:    result.Reason,
		Danmaku: &pb.Danmaku{
			Id:        result.Danmaku.ID,
			VideoId:   result.Danmaku.VideoID,
			UserId:    result.Danmaku.UserID,
			Content:   result.Danmaku.Content,
			PlayTime:  result.Danmaku.PlayTime,
			Color:     result.Danmaku.Color,
			Mode:      pb.DanmakuMode(result.Danmaku.Mode),
			CreatedAt: result.Danmaku.CreatedAt,
		},
	}

	slog.Debug("filter: gRPC 过滤请求处理完成",
		slog.String("danmaku_id", danmaku.ID),
		slog.Bool("is_blocked", result.IsBlocked),
	)

	return resp, nil
}
