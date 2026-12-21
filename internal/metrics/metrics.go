package metrics

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const readHeaderTimeout = 10 * time.Second

// Start serves the Prometheus metrics on their own server. It has no trace id
// middleware: Prometheus scrapes it directly, not through Kong.
func Start(path string, port int, l *slog.Logger) error {
	return NewServer(path, port, l).ListenAndServe()
}

// NewServer builds the metrics server. promhttp's and the http.Server's error
// output go to l instead of the standard logger.
func NewServer(path string, port int, l *slog.Logger) *http.Server {
	mux := http.NewServeMux()
	// The same handler promhttp.Handler() builds, with its error log on l. Its
	// errors (a gathering problem, a scraper that went away) need no action.
	mux.Handle(path, promhttp.InstrumentMetricHandler(
		prometheus.DefaultRegisterer,
		promhttp.HandlerFor(prometheus.DefaultGatherer, promhttp.HandlerOpts{
			ErrorLog: slog.NewLogLogger(l.Handler(), slog.LevelWarn),
		}),
	))

	return &http.Server{
		Addr:              fmt.Sprintf(":%d", port),
		Handler:           mux,
		ReadHeaderTimeout: readHeaderTimeout,
		ErrorLog:          slog.NewLogLogger(l.Handler(), slog.LevelError),
	}
}
