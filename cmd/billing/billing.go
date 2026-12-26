package billing

import (
	"fmt"
	"io"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
)

var Cmd = &cobra.Command{
	Use:     "billing",
	Aliases: []string{"bill"},
	Short:   "Manage billing, invoices, funds, and services",
	Args:    cobra.NoArgs,
}

// --- Funds / Balance ---

var fundsCmd = &cobra.Command{
	Use:   "funds",
	Short: "Manage account funds and balance",
	Args:  cobra.NoArgs,
}

var fundsBalanceCmd = &cobra.Command{
	Use:   "balance",
	Short: "Show current account balance",
	RunE: func(cmd *cobra.Command, args []string) error {
		var balance struct {
			client.RawFundsBalance `yaml:",inline"`
			ThresholdAmount        *client.Decimal `json:"threshold_amount" yaml:"thresholdamount"`
			ThresholdDays          *int32          `json:"threshold_days" yaml:"thresholddays"`
		}
		if err := client.RawGet(cmd.Context(), "/api/billing/funds/", &balance); err != nil {
			return cmdutil.APIError("getting balance", err)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, balance, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "Balance:", balance.Balance)
			output.PrintRow(tw, "Threshold Type:", balance.ThresholdType)
			output.PrintRow(tw, "Threshold Amount:", output.Pstr(balance.ThresholdAmount))
			output.PrintRow(tw, "Threshold Days:", output.Pstr(balance.ThresholdDays))
			tw.Flush()
		})
	},
}

var fundsLogCmd = &cobra.Command{
	Use:   "log",
	Short: "Show funds activity log",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		logs, err := cmdutil.FetchAll(func(page int32) ([]pidginhost.FundsLog, bool, error) {
			resp, _, err := c.BillingAPI.BillingFundsLogList(cmd.Context()).Page(page).Execute()
			if err != nil {
				return nil, false, err
			}
			if resp == nil {
				return nil, false, fmt.Errorf("server returned no response page")
			}
			return resp.Results, resp.Next.Get() != nil, nil
		})
		if err != nil {
			return cmdutil.APIError("listing funds log", err)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, logs, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "OPERATION", "AMOUNT", "BALANCE", "DATE")
			for _, l := range logs {
				output.PrintRow(tw, l.Id, l.Operation, l.Amount, l.Balance, l.Date)
			}
			tw.Flush()
		})
	},
}

// --- Deposits ---

var depositCmd = &cobra.Command{
	Use:   "deposit",
	Short: "Manage deposits",
	Args:  cobra.NoArgs,
}

var depositListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all deposits",
	RunE: func(cmd *cobra.Command, args []string) error {
		deposits, err := client.RawFetchAll[client.RawDeposit](cmd.Context(), "/api/billing/deposits/")
		if err != nil {
			return cmdutil.APIError("listing deposits", err)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, deposits, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "AMOUNT", "TOTAL", "STATUS", "DATE")
			for _, d := range deposits {
				output.PrintRow(tw, d.Id, d.Amount, d.Total, d.Status, d.Created)
			}
			tw.Flush()
		})
	},
}

var depositGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get deposit details",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var d client.RawDeposit
		if err := client.RawGet(cmd.Context(), fmt.Sprintf("/api/billing/deposits/%s/", args[0]), &d); err != nil {
			return cmdutil.APIError("getting deposit", err)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, d, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", d.Id)
			output.PrintRow(tw, "Amount:", d.Amount)
			output.PrintRow(tw, "VAT:", d.VatValue)
			output.PrintRow(tw, "Total:", d.Total)
			output.PrintRow(tw, "Status:", d.Status)
			output.PrintRow(tw, "Created:", d.Created)
			tw.Flush()
		})
	},
}

var depositCreateAmount int32

var depositCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a deposit",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		body := *pidginhost.NewDepositCreateRequest(depositCreateAmount)
		resp, _, err := c.BillingAPI.BillingDepositsCreate(cmd.Context()).DepositCreateRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("creating deposit", err)
		}
		if resp == nil {
			return fmt.Errorf("creating deposit: server returned no response")
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp,
			"Deposit created (ID: %d, Amount: %s)\n", resp.Id, resp.Amount)
	},
}

// --- Invoices ---

var invoiceCmd = &cobra.Command{
	Use:   "invoice",
	Short: "Manage invoices",
	Args:  cobra.NoArgs,
}

var invoiceListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all invoices",
	RunE: func(cmd *cobra.Command, args []string) error {
		invoices, err := client.RawFetchAll[client.RawInvoiceList](cmd.Context(), "/api/billing/invoices/")
		if err != nil {
			return cmdutil.APIError("listing invoices", err)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, invoices, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "PROFORMA", "FISCAL", "TOTAL", "STATUS", "DATE")
			for _, inv := range invoices {
				output.PrintRow(tw, inv.Id, inv.NumberProforma, inv.NumberFiscal, inv.Total, inv.Status, inv.InvoiceDate)
			}
			tw.Flush()
		})
	},
}

var invoiceGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get invoice details",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		inv, _, err := c.BillingAPI.BillingInvoicesRetrieve(cmd.Context(), args[0]).Execute()
		if err != nil {
			return cmdutil.APIError("getting invoice", err)
		}
		if inv == nil {
			return fmt.Errorf("getting invoice: server returned no invoice")
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, inv, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", inv.Id)
			output.PrintRow(tw, "Proforma:", inv.NumberProforma)
			output.PrintRow(tw, "Fiscal:", inv.NumberFiscal)
			output.PrintRow(tw, "Subtotal:", inv.Subtotal)
			output.PrintRow(tw, "VAT:", inv.VatValue)
			output.PrintRow(tw, "Total:", inv.Total)
			output.PrintRow(tw, "Status:", inv.Status)
			output.PrintRow(tw, "Date:", inv.InvoiceDate)
			output.PrintRow(tw, "Payment:", inv.PaymentMethod)
			tw.Flush()
		})
	},
}

var invoicePayCmd = &cobra.Command{
	Use:   "pay <id>",
	Short: "Pay an invoice using account funds",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf("Pay invoice %s using account funds?", args[0])) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		resp, _, err := c.BillingAPI.BillingInvoicesPayWithFundsCreate(cmd.Context(), args[0]).Execute()
		if err != nil {
			return cmdutil.APIError("paying invoice", err)
		}
		if resp == nil {
			return fmt.Errorf("paying invoice: server returned no response")
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp,
			"Invoice paid: %s\n", resp.Message)
	},
}

// --- Services ---

var serviceCmd = &cobra.Command{
	Use:   "service",
	Short: "Manage billing services",
	Args:  cobra.NoArgs,
}

var serviceListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all services",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		services, err := cmdutil.FetchAll(func(page int32) ([]pidginhost.ServiceList, bool, error) {
			resp, _, err := c.BillingAPI.BillingServicesList(cmd.Context()).Page(page).Execute()
			if err != nil {
				return nil, false, err
			}
			if resp == nil {
				return nil, false, fmt.Errorf("server returned no response page")
			}
			return resp.Results, resp.Next.Get() != nil, nil
		})
		if err != nil {
			return cmdutil.APIError("listing services", err)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, services, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "HOSTNAME", "STATUS", "PRICE", "CYCLE", "NEXT INVOICE")
			for _, s := range services {
				output.PrintRow(tw, s.Id, s.Hostname, s.Status, s.Price, s.BillingCycle, s.NextInvoice)
			}
			tw.Flush()
		})
	},
}

var serviceGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get service details",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		s, _, err := c.BillingAPI.BillingServicesRetrieve(cmd.Context(), args[0]).Execute()
		if err != nil {
			return cmdutil.APIError("getting service", err)
		}
		if s == nil {
			return fmt.Errorf("getting service %s: server returned no service", args[0])
		}
		company := "<none>"
		if co := s.Company.Get(); co != nil {
			company = fmt.Sprintf("%s (ID %d)", co.Name, co.Id)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, s, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", s.Id)
			output.PrintRow(tw, "Hostname:", s.Hostname)
			output.PrintRow(tw, "Status:", s.Status)
			output.PrintRow(tw, "Price:", s.Price)
			output.PrintRow(tw, "Billing Cycle:", s.BillingCycle)
			output.PrintRow(tw, "Next Invoice:", s.NextInvoice)
			output.PrintRow(tw, "Auto Pay:", s.AutoPayment)
			output.PrintRow(tw, "Company:", company)
			tw.Flush()
		})
	},
}

var serviceCancelCmd = &cobra.Command{
	Use:   "cancel <id>",
	Short: "Cancel a service",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf("Cancel service %s?", args[0])) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		resp, _, err := c.BillingAPI.BillingServicesCancelCreate(cmd.Context(), args[0]).Execute()
		if err != nil {
			return cmdutil.APIError("cancelling service", err)
		}
		if resp == nil {
			return fmt.Errorf("cancelling service: server returned no response")
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp,
			"Service cancelled: %s\n", resp.Message)
	},
}

var serviceAutoPayCmd = &cobra.Command{
	Use:   "toggle-auto-pay <id>",
	Short: "Toggle auto-payment for a service",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		resp, _, err := c.BillingAPI.BillingServicesToggleAutoPaymentCreate(cmd.Context(), args[0]).Execute()
		if err != nil {
			return cmdutil.APIError("toggling auto-pay", err)
		}
		if resp == nil {
			return fmt.Errorf("toggling auto-pay: server returned no response")
		}
		state := "enabled"
		if !resp.AutoPayment {
			state = "disabled"
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp,
			"Auto-pay %s: %s\n", state, resp.Message)
	},
}

// --- Subscriptions ---

var subscriptionCmd = &cobra.Command{
	Use:   "subscription",
	Short: "Manage subscriptions",
	Args:  cobra.NoArgs,
}

var subscriptionListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all subscriptions",
	RunE: func(cmd *cobra.Command, args []string) error {
		subs, err := client.RawFetchAll[client.RawSubscription](cmd.Context(), "/api/billing/subscriptions/")
		if err != nil {
			return cmdutil.APIError("listing subscriptions", err)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, subs, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "HOSTNAME", "STATUS", "TOTAL", "CREATED")
			for _, s := range subs {
				output.PrintRow(tw, s.Id, s.ServiceHostname, s.Status, s.Total, s.CreationDate)
			}
			tw.Flush()
		})
	},
}

var subscriptionGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get subscription details",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var s client.RawSubscription
		if err := client.RawGet(cmd.Context(), fmt.Sprintf("/api/billing/subscriptions/%s/", args[0]), &s); err != nil {
			return cmdutil.APIError("getting subscription", err)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, s, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", s.Id)
			output.PrintRow(tw, "Hostname:", s.ServiceHostname)
			output.PrintRow(tw, "Status:", s.Status)
			output.PrintRow(tw, "Subtotal:", s.Subtotal)
			output.PrintRow(tw, "VAT:", s.VatValue)
			output.PrintRow(tw, "Total:", s.Total)
			output.PrintRow(tw, "Created:", s.CreationDate)
			tw.Flush()
		})
	},
}

func init() {
	depositCreateCmd.Flags().Int32Var(&depositCreateAmount, "amount", 0, "Deposit amount in EUR (required)")
	depositCreateCmd.MarkFlagRequired("amount")

	fundsCmd.AddCommand(fundsBalanceCmd)
	fundsCmd.AddCommand(fundsLogCmd)

	depositCmd.AddCommand(depositListCmd)
	depositCmd.AddCommand(depositGetCmd)
	depositCmd.AddCommand(depositCreateCmd)

	invoiceCmd.AddCommand(invoiceListCmd)
	invoiceCmd.AddCommand(invoiceGetCmd)
	invoiceCmd.AddCommand(invoicePayCmd)

	serviceCmd.AddCommand(serviceListCmd)
	serviceCmd.AddCommand(serviceGetCmd)
	serviceCmd.AddCommand(serviceCancelCmd)
	serviceCmd.AddCommand(serviceAutoPayCmd)

	subscriptionCmd.AddCommand(subscriptionListCmd)
	subscriptionCmd.AddCommand(subscriptionGetCmd)

	Cmd.AddCommand(fundsCmd)
	Cmd.AddCommand(depositCmd)
	Cmd.AddCommand(invoiceCmd)
	Cmd.AddCommand(serviceCmd)
	Cmd.AddCommand(subscriptionCmd)
}
