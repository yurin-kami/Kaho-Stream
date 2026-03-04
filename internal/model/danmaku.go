package model

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Danmaku 弹幕文档模型，对应 MongoDB danmakus 集合。
//
// 文档结构:
//
//	{
//	  "_id": ObjectId("..."),
//	  "v_id": "vid_12345",
//	  "u_id": 9527,
//	  "msg": "前方高能！",
//	  "p_time": 45.5,
//	  "color": "#FFFFFF",
//	  "mode": 1,
//	  "status": 1,
//	  "created_at": ISODate("2026-03-02T22:00:00Z")
//	}
type Danmaku struct {
	ID        bson.ObjectID `bson:"_id,omitempty" json:"id"`
	VideoID   string        `bson:"v_id" json:"video_id"`
	UserID    uint64        `bson:"u_id" json:"user_id"`
	Message   string        `bson:"msg" json:"message"`
	PlayTime  float64       `bson:"p_time" json:"play_time"`
	Color     string        `bson:"color" json:"color"`
	Mode      int32         `bson:"mode" json:"mode"`
	Status    int32         `bson:"status" json:"status"`
	CreatedAt time.Time     `bson:"created_at" json:"created_at"`
}

// DanmakuCollection MongoDB 集合名称。
const DanmakuCollection = "danmakus"

// 弹幕显示模式常量。
const (
	DanmakuModeScroll = 0 // 滚动弹幕
	DanmakuModeTop    = 1 // 顶部弹幕
	DanmakuModeBottom = 2 // 底部弹幕
)

// 弹幕状态常量。
const (
	DanmakuStatusNormal int32 = 1 // 正常
	DanmakuStatusHidden int32 = 0 // 隐藏（被过滤）
)
