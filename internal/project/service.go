package project

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"time"

	gosundheit "github.com/AppsFlyer/go-sundheit"
	"github.com/AppsFlyer/go-sundheit/checks"
	"github.com/UNIwise/go-logging/logging"
	"github.com/pkg/errors"
	"github.com/uniwise/parrot/internal/cache"
	"github.com/uniwise/parrot/pkg/poedit"
	"golang.org/x/sync/semaphore"
)

type Translation struct {
	TTL      time.Duration
	Checksum string
	Data     []byte
}

type Service interface {
	GetTranslation(ctx context.Context, projectID int, languageCode, format string) (trans *Translation, err error)
	PurgeTranslation(ctx context.Context, projectID int, languageCode string) (err error)
	PurgeProject(ctx context.Context, projectID int) (err error)
	RegisterChecks(h gosundheit.Health) (err error)
}

type ServiceImpl struct {
	Client            poedit.Client
	Cache             cache.Cache
	RenewalThreshold  time.Duration
	PreFetchSemaphore *semaphore.Weighted
}

func NewService(cli poedit.Client, cache cache.Cache, renewalThreshold time.Duration) *ServiceImpl {
	return &ServiceImpl{
		Client:            cli,
		Cache:             cache,
		RenewalThreshold:  renewalThreshold,
		PreFetchSemaphore: semaphore.NewWeighted(1),
	}
}

func (s *ServiceImpl) GetTranslation(ctx context.Context, projectID int, languageCode, format string) (*Translation, error) {
	item, err := s.Cache.GetTranslation(ctx, projectID, languageCode, format)
	if err != nil && !errors.Is(err, cache.ErrCacheMiss) {
		return nil, err
	}

	if err == nil { //nolint:nestif
		expiresAt := item.CreatedAt.Add(s.Cache.GetTTL())

		if time.Until(expiresAt) < s.RenewalThreshold {
			// The pre-fetch outlives the request, but its lines still belong to it.
			l := logging.From(ctx)

			go func() {
				if !s.PreFetchSemaphore.TryAcquire(1) {
					return
				}

				defer s.PreFetchSemaphore.Release(1)

				l.Debug("Pre-fetching language",
					slog.String("language", languageCode), slog.String("format", format), slog.Int("project", projectID))

				_, _, err := s.fetchAndCacheTranslation(ctx, projectID, languageCode, format)
				if err != nil {
					// Handled: the cached translation was served and the next
					// request tries again.
					l.Warn("Failed to pre-fetch language",
						slog.String("language", languageCode), slog.String("format", format), slog.Int("project", projectID),
						slog.Any("error", err))
				}
			}()
		}

		return &Translation{
			TTL:      s.Cache.GetTTL(),
			Checksum: item.Checksum,
			Data:     item.Data,
		}, nil
	}

	data, checksum, err := s.fetchAndCacheTranslation(ctx, projectID, languageCode, format)
	if err != nil {
		return nil, err
	}

	return &Translation{
		TTL:      s.Cache.GetTTL(),
		Checksum: checksum,
		Data:     data,
	}, nil
}

func (s *ServiceImpl) PurgeTranslation(ctx context.Context, projectID int, languageCode string) error {
	return errors.New("Not implemented")
}

func (s *ServiceImpl) PurgeProject(ctx context.Context, projectID int) error {
	return errors.New("Not implemented")
}

func (s *ServiceImpl) fetchAndCacheTranslation(ctx context.Context, projectID int, languageCode, format string) ([]byte, string, error) {
	resp, err := s.Client.ExportProject(ctx, poedit.ExportProjectRequest{
		ID:       projectID,
		Language: languageCode,
		Type:     format,
		Filters:  []string{"translated"},
	})
	if err != nil {
		return nil, "", err
	}

	// TODO: Make use of injected http client, to support timeouts
	d, err := http.Get(resp.Result.URL)
	if err != nil {
		return nil, "", downloadError(err)
	}
	defer d.Body.Close()

	if d.StatusCode != http.StatusOK {
		return nil, "", errors.Errorf("Response code '%d' from download GET", d.StatusCode)
	}

	data, err := io.ReadAll(d.Body)
	if err != nil {
		return nil, "", err
	}

	checksum, err := s.Cache.SetTranslation(ctx, projectID, languageCode, format, data)
	if err != nil {
		return nil, "", err
	}

	return data, checksum, nil
}

// downloadError describes a failed export download without the export URL, a
// temporary download link, or anything derived from it such as a redirect
// target: the handler logs the error. Only network errors, which name the
// host and port but no path, keep their text.
func downloadError(err error) error {
	const msg = "Failed to download the translation export"

	var (
		opErr  *net.OpError
		urlErr *url.Error
	)

	switch {
	case errors.As(err, &opErr):
		return errors.Wrap(opErr, msg)
	case errors.As(err, &urlErr) && urlErr.Timeout():
		return errors.New(msg + ": timeout")
	default:
		return errors.New(msg)
	}
}

func (s *ServiceImpl) RegisterChecks(h gosundheit.Health) error {
	c, err := checks.NewPingCheck("cache", s.Cache)
	if err != nil {
		return errors.Wrap(err, "Failed to instantiate cache healthcheck")
	}

	if err := h.RegisterCheck(c, gosundheit.ExecutionPeriod(time.Second*10)); err != nil {
		return errors.Wrap(err, "Failed to register cache healthcheck")
	}

	return nil
}
