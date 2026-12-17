package account

import (
	"database/sql"
	"github.com/google/uuid"
	"github.com/pidginhost/ph-panel/core/internal/models"
	"github.com/pidginhost/ph-panel/core/internal/repo"
	"github.com/stretchr/testify/require"
	"os"
	"testing"
)

func fixturePlan(t *testing.T, db *sql.DB, node *models.Node) (*uuid.UUID, []string) {
	return nil, []string{models.StaticSitesCapability}
}
func fixtureSite(t *testing.T, db *sql.DB, acct *models.Account, user *models.User, d *models.Domain) func() error {
	require.NoError(t, repo.NewStaticSiteRepo(db).Upsert(t.Context(), &models.StaticSite{DomainID: d.ID, SPAMode: models.StaticSPAModeAuto}))
	return func() error { return os.WriteFile("/tmp/push", []byte(d.Name), 0600) }
}
