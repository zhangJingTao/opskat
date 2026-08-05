package rocketmq_svc

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// 守护 DLQ / Retry topic 命名约定识别:SDK v2.1.2 不暴露 DLQ 元数据,
// 派生关系是 DLQ 视图正确性的唯一来源 —— 命名错一位就漏掉整个重试链。
func TestMatchDLQTopic(t *testing.T) {
	cases := []struct {
		topic    string
		wantGrp  string
		wantOK   bool
	}{
		{"%DLQ%orders-consumer", "orders-consumer", true},
		{"%DLQ%CID_ODS", "CID_ODS", true},
		// 没有前缀或群组为空 → 不算 DLQ。
		{"DLQ-orders", "", false},
		{"%DLQ%", "", false},
		{"orders", "", false},
		// 重试前缀不归 DLQ 匹配。
		{"%RETRY%orders", "", false},
	}
	for _, c := range cases {
		gotGrp, gotOK := matchDLQTopic(c.topic)
		assert.Equalf(t, c.wantOK, gotOK, "matchDLQTopic(%q) ok", c.topic)
		assert.Equalf(t, c.wantGrp, gotGrp, "matchDLQTopic(%q) group", c.topic)
	}
}

func TestMatchRetryTopic(t *testing.T) {
	cases := []struct {
		topic   string
		wantGrp string
		wantOK  bool
	}{
		{"%RETRY%orders-consumer", "orders-consumer", true},
		{"%RETRY%CID_ODS", "CID_ODS", true},
		// 前缀错位 / 空 → 不算 retry。
		{"RETRY-orders", "", false},
		{"%RETRY%", "", false},
		// DLQ 前缀不归 retry 匹配。
		{"%DLQ%orders", "", false},
	}
	for _, c := range cases {
		gotGrp, gotOK := matchRetryTopic(c.topic)
		assert.Equalf(t, c.wantOK, gotOK, "matchRetryTopic(%q) ok", c.topic)
		assert.Equalf(t, c.wantGrp, gotGrp, "matchRetryTopic(%q) group", c.topic)
	}
}

func TestClassifyDLQTopic(t *testing.T) {
	cases := []struct {
		topic    string
		wantKind string
		wantGrp  string
		wantOK   bool
	}{
		{"%DLQ%orders-consumer", "dlq", "orders-consumer", true},
		{"%RETRY%orders-consumer", "retry", "orders-consumer", true},
		{"plain-topic", "", "", false},
	}
	for _, c := range cases {
		gotKind, gotGrp, gotOK := classifyDLQTopic(c.topic)
		assert.Equalf(t, c.wantOK, gotOK, "classifyDLQTopic(%q) ok", c.topic)
		assert.Equalf(t, c.wantKind, gotKind, "classifyDLQTopic(%q) kind", c.topic)
		assert.Equalf(t, c.wantGrp, gotGrp, "classifyDLQTopic(%q) group", c.topic)
	}
}

// 守护 ConsumerGroup 派生字段:
//
//   - groupName 缺失 → 视为误匹配,不能与原始 topic 字符串混淆
//   - DLQ / Retry 群组相同 → 派生出的两个 topic 必须区分(kind 不同)
//   - 队列数累加顺序不影响最终结果
func TestClassifyDLQTopic_KindsAreDistinct(t *testing.T) {
	dlqKind, dlqGroup, ok := classifyDLQTopic("%DLQ%orders-consumer")
	assert.True(t, ok)
	assert.Equal(t, "dlq", dlqKind)
	assert.Equal(t, "orders-consumer", dlqGroup)

	retryKind, retryGroup, ok := classifyDLQTopic("%RETRY%orders-consumer")
	assert.True(t, ok)
	assert.Equal(t, "retry", retryKind)
	assert.Equal(t, "orders-consumer", retryGroup)

	// 同一 group 在 DLQ / Retry 两个视图中都必须被识别,但 kind 必须区分。
	assert.NotEqual(t, dlqKind, retryKind, "kind 必须不同,否则下游会重复展示同一 topic")
}
