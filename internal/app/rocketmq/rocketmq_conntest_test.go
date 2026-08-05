package rocketmq

import (
	"context"
	"testing"
)

func TestRocketMQTesterBadJSON(t *testing.T) {
	if err := (&RocketMQ{}).testConnection(context.Background(), "{not json", ""); err == nil {
		t.Fatal("expected parse error for malformed config JSON")
	}
}
