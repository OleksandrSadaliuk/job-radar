package sqlite

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

func TestConcurrentUpsertAndList(t *testing.T) {
	s := openTemp(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var (
		wg       sync.WaitGroup
		upserted atomic.Int64
		listed   atomic.Int64
		errs     = make(chan error, 8)
	)
	for w := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; ctx.Err() == nil; i++ {
				id := fmt.Sprintf("w%d:%d", w, i)
				job := domain.Job{ID: id, Source: "src", ExternalID: id, Title: "Dev " + id, Company: "Co", PostedAt: time.Now()}
				if _, err := s.UpsertJobs(context.Background(), []domain.Job{job}); err != nil {
					errs <- fmt.Errorf("upsert %s: %w", id, err)
					return
				}
				upserted.Add(1)
				if _, err := s.ListJobs(context.Background(), domain.JobFilter{Sort: domain.SortScore, Limit: 20}); err != nil {
					errs <- fmt.Errorf("list: %w", err)
					return
				}
				listed.Add(1)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	all, err := s.ListJobs(context.Background(), domain.JobFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(all)) != upserted.Load() || upserted.Load() == 0 || listed.Load() == 0 {
		t.Errorf("stored %d, upserted %d, listed %d", len(all), upserted.Load(), listed.Load())
	}
}
