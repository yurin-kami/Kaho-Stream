package model

import (
	"testing"
	"time"
)

// TestUserTableName 测试 User 表名。
func TestUserTableName(t *testing.T) {
	u := User{}
	if got := u.TableName(); got != "users" {
		t.Errorf("User.TableName() = %q, 期望 %q", got, "users")
	}
}

// TestVideoTableName 测试 Video 表名。
func TestVideoTableName(t *testing.T) {
	v := Video{}
	if got := v.TableName(); got != "videos" {
		t.Errorf("Video.TableName() = %q, 期望 %q", got, "videos")
	}
}

// TestResourceTableName 测试 Resource 表名。
func TestResourceTableName(t *testing.T) {
	r := Resource{}
	if got := r.TableName(); got != "resources" {
		t.Errorf("Resource.TableName() = %q, 期望 %q", got, "resources")
	}
}

// TestUserBlockWordTableName 测试 UserBlockWord 表名。
func TestUserBlockWordTableName(t *testing.T) {
	w := UserBlockWord{}
	if got := w.TableName(); got != "user_block_words" {
		t.Errorf("UserBlockWord.TableName() = %q, 期望 %q", got, "user_block_words")
	}
}

// TestAchievementTableName 测试 Achievement 表名。
func TestAchievementTableName(t *testing.T) {
	a := Achievement{}
	if got := a.TableName(); got != "achievements" {
		t.Errorf("Achievement.TableName() = %q, 期望 %q", got, "achievements")
	}
}

// TestResourceConstants 测试资源常量。
func TestResourceConstants(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"StorageGitHub", StorageGitHub, "github"},
		{"StorageOSS", StorageOSS, "oss"},
		{"ResourceTypeAvatar", ResourceTypeAvatar, "avatar"},
		{"ResourceTypeCover", ResourceTypeCover, "cover"},
		{"ResourceTypeEmoji", ResourceTypeEmoji, "emoji"},
		{"ResourceTypeVideo", ResourceTypeVideo, "video"},
		{"ResourceTypeAttachment", ResourceTypeAttachment, "attachment"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s = %q, 期望 %q", tt.name, tt.got, tt.want)
		}
	}
}

// TestResourceStatusConstants 测试资源状态常量。
func TestResourceStatusConstants(t *testing.T) {
	if ResourceStatusNormal != 1 {
		t.Errorf("ResourceStatusNormal = %d, 期望 1", ResourceStatusNormal)
	}
	if ResourceStatusDeleted != 0 {
		t.Errorf("ResourceStatusDeleted = %d, 期望 0", ResourceStatusDeleted)
	}
	if ResourceStatusUploading != 2 {
		t.Errorf("ResourceStatusUploading = %d, 期望 2", ResourceStatusUploading)
	}
}

// TestDanmakuConstants 测试弹幕常量。
func TestDanmakuConstants(t *testing.T) {
	if DanmakuCollection != "danmakus" {
		t.Errorf("DanmakuCollection = %q, 期望 %q", DanmakuCollection, "danmakus")
	}
	if DanmakuModeScroll != 0 {
		t.Errorf("DanmakuModeScroll = %d, 期望 0", DanmakuModeScroll)
	}
	if DanmakuModeTop != 1 {
		t.Errorf("DanmakuModeTop = %d, 期望 1", DanmakuModeTop)
	}
	if DanmakuModeBottom != 2 {
		t.Errorf("DanmakuModeBottom = %d, 期望 2", DanmakuModeBottom)
	}
	if DanmakuStatusNormal != 1 {
		t.Errorf("DanmakuStatusNormal = %d, 期望 1", DanmakuStatusNormal)
	}
	if DanmakuStatusHidden != 0 {
		t.Errorf("DanmakuStatusHidden = %d, 期望 0", DanmakuStatusHidden)
	}
}

// TestDanmakuStruct 测试 Danmaku 结构体字段初始化。
func TestDanmakuStruct(t *testing.T) {
	now := time.Now()
	d := Danmaku{
		VideoID:   "vid_12345",
		UserID:    9527,
		Message:   "前方高能！",
		PlayTime:  45.5,
		Color:     "#FFFFFF",
		Mode:      DanmakuModeTop,
		Status:    DanmakuStatusNormal,
		CreatedAt: now,
	}

	if d.VideoID != "vid_12345" {
		t.Errorf("VideoID = %q, 期望 %q", d.VideoID, "vid_12345")
	}
	if d.UserID != 9527 {
		t.Errorf("UserID = %d, 期望 %d", d.UserID, 9527)
	}
	if d.PlayTime != 45.5 {
		t.Errorf("PlayTime = %f, 期望 %f", d.PlayTime, 45.5)
	}
}

// TestUserStruct 测试 User 结构体字段初始化。
func TestUserStruct(t *testing.T) {
	avatarID := "res_avatar_001"
	u := User{
		ID:       1,
		Username: "kaho",
		Email:    "kaho@example.com",
		Password: "hashed_password",
		AvatarID: &avatarID,
		Level:    5,
		Exp:      1000,
		Status:   1,
	}

	if u.Username != "kaho" {
		t.Errorf("Username = %q, 期望 %q", u.Username, "kaho")
	}
	if u.AvatarID == nil || *u.AvatarID != avatarID {
		t.Error("AvatarID 不匹配")
	}
}

// TestVideoStruct 测试 Video 结构体，特别是 VARCHAR(32) 主键。
func TestVideoStruct(t *testing.T) {
	desc := "这是一段描述"
	v := Video{
		ID:           "vid_12345",
		Title:        "测试视频",
		Description:  &desc,
		Duration:     300,
		DanmakuCount: 0,
		OwnerID:      9527,
		Status:       1,
	}

	if v.ID != "vid_12345" {
		t.Errorf("ID = %q, 期望 %q", v.ID, "vid_12345")
	}
	if v.Description == nil || *v.Description != desc {
		t.Error("Description 不匹配")
	}
}
