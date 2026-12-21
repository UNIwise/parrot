package v1

import (
	"github.com/labstack/echo/v4"
	eprom "github.com/paulfarver/echo-pack/middleware"
	"github.com/pkg/errors"
	"github.com/uniwise/parrot/internal/project"
)

type Handlers struct {
	ProjectService project.Service
}

// Register adds the v1 routes to g. Handlers log through logging.From with the
// request context, which echomw sets up.
func Register(g *echo.Group, projectService project.Service, enablePrometheus bool) error {
	h := &Handlers{
		ProjectService: projectService,
	}

	v1 := g.Group("/v1")

	if enablePrometheus {
		prom, err := eprom.Prometheus()
		if err != nil {
			return errors.Wrap(err, "failed to create prometheus middleware")
		}

		v1.Use(prom)
	}

	v1.GET("/project/:project/language/:language", h.getProjectLanguage)

	return nil
}
