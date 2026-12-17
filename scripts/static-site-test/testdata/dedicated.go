package account

import (
	"database/sql"
	"github.com/google/uuid"
	"github.com/pidginhost/ph-panel/core/internal/models"
	"github.com/pidginhost/ph-panel/core/internal/repo"
	"github.com/stretchr/testify/require"
	"os"
	"testing"

	"github.com/pidginhost/ph-panel/core/internal/service"
	"github.com/pidginhost/ph-panel/core/internal/staticsite"
	"google.golang.org/protobuf/proto"
	"time"
)

func fixturePlan(t *testing.T, db *sql.DB, node *models.Node) (*uuid.UUID, []string) {
	node.NodeType = models.NodeTypeStatic
	p := &models.Plan{Name: "Static", Kind: models.KindStatic, MaxDomains: 1, DiskSpaceMB: 512}
	require.NoError(t, repo.NewPlanRepo(db).Create(t.Context(), p))
	return &p.ID, []string{models.StaticSitesCapability, models.StaticProfileCapability}
}
func fixtureSite(t *testing.T, db *sql.DB, acct *models.Account, user *models.User, d *models.Domain) func() error {
	ctx := t.Context()
	require.Equal(t, "static", acct.RuntimeName)
	require.Nil(t, acct.DbClusterID)
	names := staticsite.NewService(db, nil, service.NewLimitChecker(db), nil, nil, time.Minute)
	require.NoError(t, names.AddName(ctx, d, "www."+d.Name))
	// Exchange the panel's real tenant protobuf over the fixture directory.
	// Only the control-plane transport is replaced.
	push := func(path string) error {
		req, err := service.NewAgentPushHooks(nil, db, nil, nil).TenantCreateRequest(ctx, acct.ID, acct, user.Username, d)
		if err != nil {
			return err
		}
		b, err := proto.Marshal(req.GetTenant())
		if err != nil {
			return err
		}
		if err = os.WriteFile(path+".new", b, 0600); err != nil {
			return err
		}
		return os.Rename(path+".new", path)
	}

	require.NoError(t, push("/tmp/initial"))
	return func() error { return push("/tmp/push") }
}
