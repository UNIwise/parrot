package rest

import (
	"context"
	"fmt"
	"log/slog"

	gosundheit "github.com/AppsFlyer/go-sundheit"
	healthhttp "github.com/AppsFlyer/go-sundheit/http"
	"github.com/UNIwise/go-logging/echomw"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/pkg/errors"
	"github.com/uniwise/parrot/internal/project"
	v1 "github.com/uniwise/parrot/internal/rest/v1"
)

const (
	gzipCompressionLevel = 5
)

type Server struct {
	Echo *echo.Echo
}

func NewServer(l *slog.Logger, projectService project.Service, enablePrometheus bool) (*Server, error) {
	e := echo.New()
	echomw.RouteEchoLogs(e, l)

	e.HideBanner = true
	e.HidePort = true
	e.Validator = NewValidator()

	gzip := middleware.GzipWithConfig(middleware.GzipConfig{
		Level: gzipCompressionLevel,
	})

	// The API routes, and every unknown path, go through echomw. It must stay
	// first: it recovers panics, so it wraps everything else, and every later
	// log line takes its logger from the request context (logging.From). It
	// takes Kong's X-Trace-ID and only makes one up, with a warning, when it is
	// missing. It replaces Echo's Recover and RequestID middleware.
	api := e.Group("", echomw.Middleware(l), gzip)

	if err := v1.Register(api, projectService, enablePrometheus); err != nil {
		return nil, err
	}

	h := gosundheit.New()

	if err := projectService.RegisterChecks(h); err != nil {
		return nil, errors.Wrap(err, "Failed to register healthchecks")
	}

	// Kubernetes calls /health directly, not through Kong, so it stays outside
	// echomw: otherwise every probe would log a missing trace id warning.
	e.GET("/health", echo.WrapHandler(healthhttp.HandleHealthJSON(h)), middleware.Recover(), gzip)

	return &Server{
		Echo: e,
	}, nil
}

func (s *Server) Start(port int) error {
	return s.Echo.Start(fmt.Sprintf(":%d", port))
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.Echo.Shutdown(ctx)
}
