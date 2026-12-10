package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// PublishChannel sends a message to a full Redis Pub/Sub channel. Unlike cache
// keys, realtime channels keep their own protocol namespace and do not get the
// cache key prefix.
func (c *Client) PublishChannel(ctx context.Context, channel string, value any) (int64, error) {
	if strings.TrimSpace(channel) == "" || strings.ContainsAny(channel, "\r\n\t ") {
		return 0, fmt.Errorf("redis channel contains an unsupported character")
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return 0, fmt.Errorf("marshal redis publish value: %w", err)
	}
	receivers, err := c.client.Publish(ctx, channel, payload).Result()
	if err != nil {
		return 0, mapError(err)
	}
	return receivers, nil
}
