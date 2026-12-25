package billing

import (
	"fmt"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
)

var serviceCycleCmd = &cobra.Command{
	Use:   "change-billing-cycle <id>",
	Short: "Change how often a service is billed",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cycle, _ := cmd.Flags().GetInt32("cycle-id")
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(),
			fmt.Sprintf("Move service %s to billing cycle %d? Its price changes, and an open invoice is cancelled and issued again.", args[0], cycle)) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		body := *pidginhost.NewChangeBillingCycleRequest(cycle)
		resp, _, err := c.BillingAPI.BillingServicesChangeBillingCycleCreate(cmd.Context(), args[0]).ChangeBillingCycleRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("changing billing cycle", err)
		}
		if resp == nil {
			return fmt.Errorf("changing billing cycle: server returned no response")
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp,
			"Service %s billing cycle is now %s.\n", args[0], resp.BillingCycle)
	},
}

var serviceCompanyCmd = &cobra.Command{
	Use:   "change-company <id>",
	Short: "Change who a service is invoiced to",
	Long: "Change who a service is invoiced to: one of the account's companies\n" +
		"(--company-id) or the account holder as a person (--personal).\n\n" +
		"VAT follows the new customer, so the total can change.",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		personal, _ := cmd.Flags().GetBool("personal")
		if personal == cmd.Flags().Changed("company-id") {
			return fmt.Errorf("pass exactly one of --company-id or --personal")
		}
		var body pidginhost.ChangeCompanyRequest
		target := "the account holder"
		if personal {
			// The API reads a missing company_id as null too, so always send it.
			body.SetCompanyIdNil()
		} else {
			id, _ := cmd.Flags().GetInt32("company-id")
			if id <= 0 {
				return fmt.Errorf("--company-id must be positive")
			}
			body.SetCompanyId(id)
			target = fmt.Sprintf("company %d", id)
		}
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(),
			fmt.Sprintf("Invoice service %s to %s? VAT is recalculated, and an open invoice is updated.", args[0], target)) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		resp, _, err := c.BillingAPI.BillingServicesChangeCompanyCreate(cmd.Context(), args[0]).ChangeCompanyRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("changing company", err)
		}
		if resp == nil {
			return fmt.Errorf("changing company: server returned no response")
		}
		if personal {
			if resp.Company != nil {
				return fmt.Errorf("changing company: service %s is still invoiced to %v", args[0], resp.Company["name"])
			}
		} else {
			// The model is a free-form object, so the ID decodes as a float.
			if got, ok := resp.Company["id"].(float64); !ok || got != float64(body.GetCompanyId()) {
				return fmt.Errorf("changing company: asked for %s, service %s is still invoiced to %v", target, args[0], resp.Company)
			}
			target = fmt.Sprint(resp.Company["name"])
		}
		// The SDK marshaler drops company when it is null. Keep the explicit
		// confirmation that billing has moved to the account holder.
		type result pidginhost.ChangeCompanyResponse
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), result(*resp),
			"Service %s is now invoiced to %s.\n", args[0], target)
	},
}

func init() {
	serviceCycleCmd.Flags().Int32("cycle-id", 0, "Billing cycle ID (required)")
	serviceCycleCmd.MarkFlagRequired("cycle-id")

	serviceCompanyCmd.Flags().Int32("company-id", 0, "Company to invoice, see: phctl account company list")
	serviceCompanyCmd.Flags().Bool("personal", false, "Invoice the account holder instead of a company")

	serviceCmd.AddCommand(serviceCycleCmd, serviceCompanyCmd)
}
