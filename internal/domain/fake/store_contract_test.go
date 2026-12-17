package fake

import (
	"testing"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/domain/storetest"
)

func TestStoreContract(t *testing.T) {
	storetest.Run(t, func(t *testing.T) domain.Store {
		s := NewStore()
		t.Cleanup(func() { _ = s.Close() })
		return s
	})
}
