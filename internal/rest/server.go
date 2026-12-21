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

	e.Use(middleware.Recover())
	e.Use(middleware.RequestID())
	e.Use(middleware.GzipWithConfig(middleware.GzipConfig{
		Level: gzipCompressionLevel,
	}))

	if err := v1.Register(e, l, projectService, enablePrometheus); err != nil {
		return nil, err
	}

	h := gosundheit.New()

	if err := projectService.RegisterChecks(h); err != nil {
		return nil, errors.Wrap(err, "Failed to register healthchecks")
	}

	e.GET("/health", echo.WrapHandler(healthhttp.HandleHealthJSON(h)))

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
