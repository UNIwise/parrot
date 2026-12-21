package cache

import (
	"context"
	"testing"

	"github.com/UNIwise/go-logging/logging"
	"github.com/UNIwise/go-logging/logtest"
	"github.com/UNIwise/go-logging/traceid"
)

func TestRedisLoggerWritesThroughSlog(t *testing.T) {
	t.Parallel()

	logger, rec := logtest.Capture(t)

	(&RedisLogger{Logger: logger}).Printf(context.Background(), "redis: connection pool timeout after %d tries", 3)

	rec.Assert(t, "redis: connection pool timeout after 3 tries", "component", "redis", "level", "WARN")
}

// go-redis passes the command's context, so a line written while handling a
// request carries its trace id.
func TestRedisLoggerCarriesTheTraceID(t *testing.T) {
	t.Parallel()

	logger, rec := logtest.Capture(t)

	(&RedisLogger{Logger: logger}).Printf(traceid.With(context.Background(), "t-1"), "redis: discarding bad connection")

	rec.Assert(t, "redis: discarding bad connection", logging.TraceIDKey, "t-1", "component", "redis")
}
