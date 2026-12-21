package cache

import (
	"context"
	"testing"

	"github.com/UNIwise/go-logging/logtest"
)

func TestRedisLoggerWritesThroughSlog(t *testing.T) {
	t.Parallel()

	logger, rec := logtest.Capture(t)

	(&RedisLogger{Logger: logger}).Printf(context.Background(), "redis: connection pool timeout after %d tries", 3)

	rec.Assert(t, "redis: connection pool timeout after 3 tries", "component", "redis")
}
