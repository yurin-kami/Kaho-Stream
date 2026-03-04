package gateway

import (
	"context"
	"encoding/json"
	"log/slog"

	pb "github.com/yurin-kami/Kaho-Stream/api/proto/gen"
	"github.com/yurin-kami/Kaho-Stream/internal/gateway/ws"
)

// GRPCServer 实现 PusherServiceServer 接口。
// 接收 Pusher 推送的弹幕，通过 WebSocket Hub 分发给目标用户。
type GRPCServer struct {
	pb.UnimplementedPusherServiceServer
	hub *ws.Hub
}

// NewGRPCServer 创建 Gateway gRPC 服务端。
func NewGRPCServer(hub *ws.Hub) *GRPCServer {
	return &GRPCServer{hub: hub}
}

// PushDanmaku 接收 Pusher 推送的弹幕，通过 Hub 分发给指定用户。
//
// 流程:
//  1. 将 proto Danmaku 转换为 WebSocket DanmakuData
//  2. 序列化为 WebSocket Message 格式
//  3. 调用 Hub.SendToUsers 精准推送给目标用户
//  4. 返回成功/失败计数
func (s *GRPCServer) PushDanmaku(_ context.Context, req *pb.PushDanmakuRequest) (*pb.PushDanmakuResponse, error) {
	if req.Danmaku == nil || len(req.UserIds) == 0 {
		return &pb.PushDanmakuResponse{
			SuccessCount: 0,
			FailCount:    0,
		}, nil
	}

	// proto Danmaku → ws.DanmakuData
	danmakuData := &ws.DanmakuData{
		ID:        req.Danmaku.Id,
		UserID:    req.Danmaku.UserId,
		Content:   req.Danmaku.Content,
		PlayTime:  req.Danmaku.PlayTime,
		Color:     req.Danmaku.Color,
		Mode:      int(req.Danmaku.Mode),
		CreatedAt: req.Danmaku.CreatedAt,
	}

	// 序列化为 WebSocket Message
	danmakuJSON, err := json.Marshal(danmakuData)
	if err != nil {
		slog.Error("gRPC: 弹幕序列化失败",
			slog.String("danmaku_id", req.Danmaku.Id),
			slog.String("error", err.Error()),
		)
		return &pb.PushDanmakuResponse{
			SuccessCount: 0,
			FailCount:    int32(len(req.UserIds)),
		}, nil
	}

	msgData, err := json.Marshal(ws.Message{
		Type: ws.MsgTypeDanmaku,
		Data: danmakuJSON,
	})
	if err != nil {
		slog.Error("gRPC: 消息序列化失败",
			slog.String("danmaku_id", req.Danmaku.Id),
			slog.String("error", err.Error()),
		)
		return &pb.PushDanmakuResponse{
			SuccessCount: 0,
			FailCount:    int32(len(req.UserIds)),
		}, nil
	}

	// 通过 Hub 精准推送
	sent := s.hub.SendToUsers(req.UserIds, msgData)

	failCount := int32(len(req.UserIds)) - int32(sent)
	if failCount < 0 {
		failCount = 0
	}

	slog.Debug("gRPC: 弹幕推送完成",
		slog.String("video_id", req.Danmaku.VideoId),
		slog.String("danmaku_id", req.Danmaku.Id),
		slog.Int("target_users", len(req.UserIds)),
		slog.Int("sent", sent),
	)

	return &pb.PushDanmakuResponse{
		SuccessCount: int32(sent),
		FailCount:    failCount,
	}, nil
}
