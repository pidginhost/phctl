package billing

import (
	"fmt"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

var fundsNotificationCmd = &cobra.Command{
	Use:   "notification-settings",
	Short: "Set when to be warned about a low balance",
	Long: "Set when to be warned about a low balance.\n\n" +
		"  --type fixed --amount 25   warn below a fixed balance\n" +
		"  --type days --days 7       warn when the balance covers fewer days of usage\n" +
		"  --type disabled            do not warn\n\n" +
		"See the current setting with: phctl billing funds balance",
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		flags := cmd.Flags()
		kind, _ := flags.GetString("type")
		amount, days := flags.Changed("amount"), flags.Changed("days")
		body := *pidginhost.NewLowBalanceSettingsRequest(pidginhost.ThresholdTypeEnum(kind))
		// The API ignores a value that does not belong to the type, so refuse it here.
		switch body.ThresholdType {
		case pidginhost.THRESHOLDTYPEENUM_FIXED:
			if !amount || days {
				return fmt.Errorf("--type fixed takes --amount and no --days")
			}
			v, _ := flags.GetString("amount")
			body.SetThresholdAmount(v)
		case pidginhost.THRESHOLDTYPEENUM_DAYS:
			if !days || amount {
				return fmt.Errorf("--type days takes --days and no --amount")
			}
			v, _ := flags.GetInt32("days")
			body.SetThresholdDays(v)
		case pidginhost.THRESHOLDTYPEENUM_DISABLED:
			if amount || days {
				return fmt.Errorf("--type disabled takes no --amount or --days")
			}
		default:
			return fmt.Errorf("--type must be disabled, fixed or days, not %q", kind)
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		resp, _, err := c.BillingAPI.BillingFundsNotificationSettingsCreate(cmd.Context()).LowBalanceSettingsRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("updating low-balance notification", err)
		}
		if resp == nil {
			return fmt.Errorf("updating low-balance notification: server returned no response")
		}
		if resp.ThresholdType != kind {
			return fmt.Errorf("updating low-balance notification: asked for %s, server still reports %s", kind, resp.ThresholdType)
		}
		limit := ""
		if v := resp.ThresholdAmount.Get(); v != nil {
			limit = ", below " + *v
		} else if v := resp.ThresholdDays.Get(); v != nil {
			limit = fmt.Sprintf(", below %d days of usage", *v)
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp,
			"Low-balance notification: %s%s\n", resp.ThresholdType, limit)
	},
}

func init() {
	fundsNotificationCmd.Flags().String("type", "", "When to warn: disabled, fixed or days (required)")
	fundsNotificationCmd.Flags().String("amount", "", "Balance to warn below, 1 to 10000 (with --type fixed)")
	fundsNotificationCmd.Flags().Int32("days", 0, "Days of usage to warn below, 1 to 90 (with --type days)")
	fundsNotificationCmd.MarkFlagRequired("type")
	fundsCmd.AddCommand(fundsNotificationCmd)
}
