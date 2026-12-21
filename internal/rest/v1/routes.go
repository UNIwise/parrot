package v1

import (
	"log/slog"

	"github.com/labstack/echo/v4"
	eprom "github.com/paulfarver/echo-pack/middleware"
	"github.com/pkg/errors"
	"github.com/uniwise/parrot/internal/project"
)

type Handlers struct {
	ProjectService project.Service
}

type HandlerFunction func(ctx echo.Context, l *slog.Logger) error

func Register(e *echo.Echo, l *slog.Logger, projectService project.Service, enablePrometheus bool) error {
	h := &Handlers{
		ProjectService: projectService,
	}

	g := e.Group("/v1")

	if enablePrometheus {
		prom, err := eprom.Prometheus()
		if err != nil {
			return errors.Wrap(err, "failed to create prometheus middleware")
		}

		g.Use(prom)
	}

	g.GET("/project/:project/language/:language", wrap(h.getProjectLanguage, l))

	return nil
}

func wrap(fn HandlerFunction, logger *slog.Logger) echo.HandlerFunc {
	return func(ctx echo.Context) error {
		l := logger.With(
			slog.String("method", ctx.Request().Method),
			slog.String("path", ctx.Request().URL.Path),
			slog.String("request_id", ctx.Response().Header().Get(echo.HeaderXRequestID)),
		)

		return fn(ctx, l)
	}
}
