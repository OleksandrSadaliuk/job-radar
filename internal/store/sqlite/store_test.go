package sqlite

import (
	"testing"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/domain/storetest"
)

var _ domain.Store = (*Store)(nil)

func TestStoreContract(t *testing.T) {
	storetest.Run(t, func(t *testing.T) domain.Store { return openTemp(t) })
}
