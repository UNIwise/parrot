package v1

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/UNIwise/go-logging/logging"
	"github.com/labstack/echo/v4"
	"github.com/uniwise/parrot/pkg/poedit"
)

type getProjectLanguageRequest struct {
	Project  int    `param:"project"                 validate:"required"`
	Language string `param:"language"                validate:"required,languageCode"`
	Format   string `                 query:"format" validate:"omitempty,oneof=po pot mo xls xlsx csv ini resw resx android_strings apple_strings xliff properties key_value_json json yml xlf xmb xtb arb rise_360_xliff"` //nolint:lll
}

func (h *Handlers) getProjectLanguage(ctx echo.Context) error {
	l := logging.From(ctx.Request().Context())

	req := new(getProjectLanguageRequest)
	if err := ctx.Bind(req); err != nil {
		// Bad input is an expected outcome, not an error. The bind error quotes
		// the raw input, so its text is not logged.
		l.Info("Error binding request")

		return echo.ErrBadRequest
	}

	if err := ctx.Validate(req); err != nil {
		// The validation error names the failing fields, not their values.
		// The raw values are untrusted input and are only logged once valid.
		l.Info("Error validating request", slog.Any("error", err))

		return echo.ErrBadRequest
	}

	l = l.With(
		slog.Int("project", req.Project),
		slog.String("language", req.Language),
		slog.String("format", req.Format),
	)

	format := "key_value_json"
	if req.Format != "" {
		format = req.Format
	}

	// Validation only lets formats through that ContentMetaMap knows, so this
	// is reached only when the two lists drift apart: a bug, hence Error.
	contentMeta, err := poedit.GetContentMeta(format)
	if err != nil {
		l.Error("No content meta found for format", slog.String("format", format), slog.Any("error", err))

		return echo.ErrBadRequest
	}

	trans, err := h.ProjectService.GetTranslation(
		ctx.Request().Context(),
		req.Project,
		req.Language,
		format,
	)
	if errors.Is(err, context.Canceled) {
		return echo.NewHTTPError(499, "client closed request")
	}

	if err != nil {
		switch err.(type) {
		case *poedit.ProjectPermissionDeniedError:
			return echo.ErrBadRequest
		case *poedit.LanguageNotFoundError:
			return echo.ErrNotFound
		default:
			l.Error("Error retrieving translation", slog.Any("error", err))

			return echo.ErrInternalServerError
		}
	}

	if ctx.Request() == nil {
		l.Error("Request is nil")

		return errors.New("request is nil")
	}

	if ctx.Request().Header.Get("If-None-Match") == trans.Checksum {
		return ctx.NoContent(http.StatusNotModified)
	}

	ctx.Response().Header().Add("Etag", trans.Checksum)
	ctx.Response().Header().Add("Cache-Control", fmt.Sprintf("max-age=%.0f", trans.TTL.Seconds()))
	ctx.Response().Header().Add("Content-Disposition", fmt.Sprintf("filename=%d-%s.%s", req.Project, req.Language, contentMeta.Extension))
	ctx.Response().Header().Add("Content-Transfer-Encoding", "8bit")

	return ctx.Stream(http.StatusOK, contentMeta.Type, bytes.NewReader(trans.Data))
}
