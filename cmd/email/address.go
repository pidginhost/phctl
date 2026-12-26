package email

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

// --- Sandbox addresses ---

var sandboxAddressCmd = &cobra.Command{
	Use:     "sandbox-address",
	Aliases: []string{"sandbox-addresses"},
	Short:   "Manage the addresses a service in sandbox mode can send to",
	Args:    cobra.NoArgs,
}

var sandboxAddressListCmd = &cobra.Command{
	Use:   "list",
	Short: "List sandbox addresses",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		api, err := newAPI()
		if err != nil {
			return err
		}
		service := given(cmd, "service", cmd.Flags().GetInt32)
		addresses, err := fetchAll("listing sandbox addresses",
			func(page int32) (*pidginhost.PaginatedSandboxAddressList, *http.Response, error) {
				if service != nil {
					return api.EmailServicesSandboxAddressesList(cmd.Context(), *service).Page(page).Execute()
				}
				return api.EmailSandboxAddressesList(cmd.Context()).Page(page).Execute()
			})
		if err != nil {
			return err
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), addresses, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "ADDRESS", "VERIFIED", "CREATED")
			for _, a := range addresses {
				output.PrintRow(tw, a.Id, a.Address, output.Pstr(a.VerifiedAt.Get()), a.CreatedAt)
			}
			tw.Flush()
		})
	},
}

var sandboxAddressGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get a sandbox address",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := callOn(cmd, args[0], "getting sandbox address", "",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*pidginhost.SandboxAddress, *http.Response, error) {
				return api.EmailSandboxAddressesRetrieve(ctx, id).Execute()
			})
		if err != nil {
			return err
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), a, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", a.Id)
			output.PrintRow(tw, "Address:", a.Address)
			output.PrintRow(tw, "Verified:", output.Pstr(a.VerifiedAt.Get()))
			output.PrintRow(tw, "Created:", a.CreatedAt)
			tw.Flush()
		})
	},
}

var sandboxAddressAddCmd = &cobra.Command{
	Use:     "add",
	Aliases: []string{"create"},
	Short:   "Add a sandbox address and email it a verification link",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		service, _ := cmd.Flags().GetInt32("service")
		address, _ := cmd.Flags().GetString("address")
		api, err := newAPI()
		if err != nil {
			return err
		}
		a, _, err := api.EmailServicesSandboxAddressesCreate(cmd.Context(), service).
			SandboxAddressRequest(*pidginhost.NewSandboxAddressRequest(address)).Execute()
		if err != nil {
			return cmdutil.APIError("adding sandbox address", err)
		}
		if a == nil {
			return fmt.Errorf("adding sandbox address: server returned no address")
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), a,
			"Sandbox address %s added (ID: %d). It can receive mail once its owner opens the verification link.\n", a.Address, a.Id)
	},
}

var sandboxAddressDeleteCmd = &cobra.Command{
	Use:     "delete <id>",
	Aliases: []string{"rm"},
	Short:   "Delete a sandbox address",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remove(cmd, args[0], "sandbox address",
			"Delete sandbox address %d? A service in sandbox mode can no longer send to it.",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*http.Response, error) {
				return api.EmailSandboxAddressesDestroy(ctx, id).Execute()
			})
	},
}

// --- Suppressions ---

var suppressionCmd = &cobra.Command{
	Use:     "suppression",
	Aliases: []string{"suppressions"},
	Short:   "Manage the addresses a service must not send to",
	Args:    cobra.NoArgs,
}

var suppressionListCmd = &cobra.Command{
	Use:   "list",
	Short: "List suppressed addresses",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		api, err := newAPI()
		if err != nil {
			return err
		}
		service := given(cmd, "service", cmd.Flags().GetInt32)
		entries, err := fetchAll("listing suppressions",
			func(page int32) (*pidginhost.PaginatedSuppressionEntryList, *http.Response, error) {
				if service != nil {
					return api.EmailServicesSuppressionsList(cmd.Context(), *service).Page(page).Execute()
				}
				return api.EmailSuppressionsList(cmd.Context()).Page(page).Execute()
			})
		if err != nil {
			return err
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), entries, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "ADDRESS", "REASON", "CREATED", "DETAIL")
			for _, e := range entries {
				output.PrintRow(tw, e.Id, e.Address, e.Reason, e.CreatedAt, e.Detail)
			}
			tw.Flush()
		})
	},
}

var suppressionGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get a suppressed address",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		e, err := callOn(cmd, args[0], "getting suppression", "",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*pidginhost.SuppressionEntry, *http.Response, error) {
				return api.EmailSuppressionsRetrieve(ctx, id).Execute()
			})
		if err != nil {
			return err
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), e, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", e.Id)
			output.PrintRow(tw, "Address:", e.Address)
			output.PrintRow(tw, "Reason:", e.Reason)
			output.PrintRow(tw, "Detail:", e.Detail)
			output.PrintRow(tw, "Created:", e.CreatedAt)
			tw.Flush()
		})
	},
}

var suppressionAddCmd = &cobra.Command{
	Use:     "add",
	Aliases: []string{"create"},
	Short:   "Stop a service from sending to an address",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		service, _ := cmd.Flags().GetInt32("service")
		address, _ := cmd.Flags().GetString("address")
		body := pidginhost.SuppressionAddRequest{
			Address: address, Detail: given(cmd, "detail", cmd.Flags().GetString),
		}
		api, err := newAPI()
		if err != nil {
			return err
		}
		e, r, err := api.EmailServicesSuppressionsCreate(cmd.Context(), service).SuppressionAddRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("adding suppression", err)
		}
		if e == nil {
			return fmt.Errorf("adding suppression: server returned no entry")
		}
		if body.Detail != nil && e.Detail != strings.TrimSpace(*body.Detail) {
			return fmt.Errorf("adding suppression: %s is suppressed as entry %d, which keeps its detail %q", e.Address, e.Id, e.Detail)
		}
		// The API answers 200 with the old entry instead of adding a second one.
		if r.StatusCode == http.StatusOK {
			return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), e,
				"%s was already suppressed (ID: %d, reason: %s).\n", e.Address, e.Id, e.Reason)
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), e,
			"%s is suppressed (ID: %d).\n", e.Address, e.Id)
	},
}

var suppressionDeleteCmd = &cobra.Command{
	Use:     "delete <id>",
	Aliases: []string{"rm"},
	Short:   "Allow sending to a suppressed address again",
	Long: `Allow sending to a suppressed address again.

The API refuses this for an address suppressed after a spam complaint.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remove(cmd, args[0], "suppression",
			"Delete suppression %d? The service can send to the address again.",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*http.Response, error) {
				return api.EmailSuppressionsDestroy(ctx, id).Execute()
			})
	},
}

func init() {
	for _, cmd := range []*cobra.Command{sandboxAddressListCmd, suppressionListCmd} {
		cmd.Flags().Int32("service", 0, "Only this email service ID")
	}
	for _, cmd := range []*cobra.Command{sandboxAddressAddCmd, suppressionAddCmd} {
		cmd.Flags().Int32("service", 0, "Email service ID (required)")
		cmd.Flags().String("address", "", "Email address (required)")
		_ = cmd.MarkFlagRequired("service")
		_ = cmd.MarkFlagRequired("address")
	}
	suppressionAddCmd.Flags().String("detail", "", "Note on why the address is suppressed")

	sandboxAddressCmd.AddCommand(sandboxAddressListCmd)
	sandboxAddressCmd.AddCommand(sandboxAddressGetCmd)
	sandboxAddressCmd.AddCommand(sandboxAddressAddCmd)
	sandboxAddressCmd.AddCommand(sandboxAddressDeleteCmd)

	suppressionCmd.AddCommand(suppressionListCmd)
	suppressionCmd.AddCommand(suppressionGetCmd)
	suppressionCmd.AddCommand(suppressionAddCmd)
	suppressionCmd.AddCommand(suppressionDeleteCmd)
}
