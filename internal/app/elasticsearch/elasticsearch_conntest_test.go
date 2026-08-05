package elasticsearch

import (
	"context"
	"testing"
)

func TestElasticsearchTesterBadJSON(t *testing.T) {
	if err := (&Elasticsearch{}).testConnection(context.Background(), "{not json", ""); err == nil {
		t.Fatal("expected parse error for malformed config JSON")
	}
}
