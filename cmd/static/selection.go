package static

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

func (c target) forService(id int64) target {
	c.base += fmt.Sprintf("%d/sites", id)
	return c
}

// Service hostnames are editable labels. Only the sites API identifies the
// subscription that owns a domain. Never guess on a partial inventory.
func (c target) selectService(ctx context.Context, domain string) (int64, error) {
	rows, err := c.subscriptions(ctx)
	if err != nil {
		return 0, err
	}
	var active []int64
	for _, row := range rows {
		if row.Status == "active" || row.Status == "postponed_cancellation" {
			active = append(active, row.ID)
		}
	}
	switch len(active) {
	case 0:
		return 0, errors.New("no active static hosting subscription in this context")
	case 1:
		return active[0], nil
	}
	if domain == "" {
		return 0, errors.New("multiple subscriptions available, choose --service ID from phctl static services")
	}
	var match int64
	for _, id := range active {
		sites, err := c.forService(id).listSites(ctx)
		if err != nil {
			return 0, fmt.Errorf("cannot check sites for service %d, specify --service ID: %w", id, err)
		}
		for _, s := range sites {
			if s.Domain != domain {
				continue
			}
			if match != 0 {
				return 0, errors.New("multiple matching sites, specify --service ID")
			}
			match = id
		}
	}
	if match == 0 {
		return 0, fmt.Errorf("site %s not found on active subscriptions, check phctl static services", domain)
	}
	return match, nil
}

type addRequest struct {
	Domain string `json:"domain"`
}

func addSite(ctx context.Context, c target, cmd *cobra.Command, args []string) error {
	var added site
	c.claims = args[0]
	code, err := c.request(ctx, http.MethodPost, c.path(""), addRequest{Domain: args[0]}, "", &added)
	if err != nil {
		return err
	}
	if code != http.StatusCreated || added.Domain != args[0] || added.State != "live" || added.Live != "" {
		return errors.New("could not confirm creation, check phctl static sites before retrying")
	}
	return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), added, "Added site %s\n", added.Domain)
}
