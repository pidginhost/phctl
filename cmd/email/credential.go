package email

import (
	"context"
	"fmt"
	"io"
	"net/http"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

// --- API credentials ---

var apiCredentialCmd = &cobra.Command{
	Use:     "api-credential",
	Aliases: []string{"api-credentials"},
	Short:   "Manage the API keys 'email send' uses",
	Args:    cobra.NoArgs,
}

var apiCredentialListCmd = &cobra.Command{
	Use:   "list",
	Short: "List API credentials",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		api, err := newAPI()
		if err != nil {
			return err
		}
		service := given(cmd, "service", cmd.Flags().GetInt32)
		creds, err := fetchAll("listing API credentials",
			func(page int32) (*pidginhost.PaginatedApiCredentialList, *http.Response, error) {
				if service != nil {
					return api.EmailServicesApiCredentialsList(cmd.Context(), *service).Page(page).Execute()
				}
				return api.EmailApiCredentialsList(cmd.Context()).Page(page).Execute()
			})
		if err != nil {
			return err
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), creds, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "LABEL", "KEY PREFIX", "ACTIVE", "LAST USED", "CREATED", "REVOKED")
			for _, c := range creds {
				output.PrintRow(tw, c.Id, c.Label, c.KeyPrefix, c.Active, output.Pstr(c.LastUsedAt.Get()),
					c.CreatedAt, output.Pstr(c.RevokedAt.Get()))
			}
			tw.Flush()
		})
	},
}

var apiCredentialGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get an API credential, without its key",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := callOn(cmd, args[0], "getting API credential", "",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*pidginhost.ApiCredential, *http.Response, error) {
				return api.EmailApiCredentialsRetrieve(ctx, id).Execute()
			})
		if err != nil {
			return err
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), c, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", c.Id)
			output.PrintRow(tw, "Label:", c.Label)
			output.PrintRow(tw, "Key prefix:", c.KeyPrefix)
			output.PrintRow(tw, "Active:", c.Active)
			output.PrintRow(tw, "Last used:", output.Pstr(c.LastUsedAt.Get()))
			output.PrintRow(tw, "Created:", c.CreatedAt)
			output.PrintRow(tw, "Revoked:", output.Pstr(c.RevokedAt.Get()))
			tw.Flush()
		})
	},
}

var apiCredentialCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create an API credential and print its key once",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		service, _ := cmd.Flags().GetInt32("service")
		api, err := newAPI()
		if err != nil {
			return err
		}
		body := pidginhost.CredentialCreateRequest{Label: given(cmd, "label", cmd.Flags().GetString)}
		c, r, err := api.EmailServicesApiCredentialsCreate(cmd.Context(), service).CredentialCreateRequest(body).Execute()
		if err != nil {
			return secretError("creating API credential", r, err)
		}
		if c == nil {
			return fmt.Errorf("creating API credential: server returned no credential")
		}
		if c.Key == "" {
			return fmt.Errorf("creating API credential: server returned no key for credential %d, delete it and create another", c.Credential.Id)
		}
		return printSecret(cmd, c, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", c.Credential.Id)
			output.PrintRow(tw, "Label:", c.Credential.Label)
			output.PrintRow(tw, "Key:", c.Key)
			tw.Flush()
			fmt.Fprintln(w, "Save the key now, it is not shown again.")
		})
	},
}

var apiCredentialDeleteCmd = &cobra.Command{
	Use:     "delete <id>",
	Aliases: []string{"revoke", "rm"},
	Short:   "Revoke an API credential",
	Long: `Revoke an API credential.

The key stops working. The credential stays in the list as not active.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remove(cmd, args[0], "API credential",
			"Revoke API credential %d? Programs that use it can no longer send mail.",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*http.Response, error) {
				return api.EmailApiCredentialsDestroy(ctx, id).Execute()
			})
	},
}

// --- SMTP credentials ---

var smtpCredentialCmd = &cobra.Command{
	Use:     "smtp-credential",
	Aliases: []string{"smtp-credentials"},
	Short:   "Manage the SMTP logins of an email service",
	Args:    cobra.NoArgs,
}

var smtpCredentialListCmd = &cobra.Command{
	Use:   "list",
	Short: "List SMTP credentials",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		api, err := newAPI()
		if err != nil {
			return err
		}
		service := given(cmd, "service", cmd.Flags().GetInt32)
		creds, err := fetchAll("listing SMTP credentials",
			func(page int32) (*pidginhost.PaginatedSmtpCredentialList, *http.Response, error) {
				if service != nil {
					return api.EmailServicesSmtpCredentialsList(cmd.Context(), *service).Page(page).Execute()
				}
				return api.EmailSmtpCredentialsList(cmd.Context()).Page(page).Execute()
			})
		if err != nil {
			return err
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), creds, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "LABEL", "USERNAME", "ACTIVE", "CREATED", "REVOKED")
			for _, c := range creds {
				output.PrintRow(tw, c.Id, c.Label, c.Username, c.Active, c.CreatedAt, output.Pstr(c.RevokedAt.Get()))
			}
			tw.Flush()
		})
	},
}

var smtpCredentialGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get an SMTP credential, without its password",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := callOn(cmd, args[0], "getting SMTP credential", "",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*pidginhost.SmtpCredential, *http.Response, error) {
				return api.EmailSmtpCredentialsRetrieve(ctx, id).Execute()
			})
		if err != nil {
			return err
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), c, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", c.Id)
			output.PrintRow(tw, "Label:", c.Label)
			output.PrintRow(tw, "Username:", c.Username)
			output.PrintRow(tw, "Active:", c.Active)
			output.PrintRow(tw, "Created:", c.CreatedAt)
			output.PrintRow(tw, "Revoked:", output.Pstr(c.RevokedAt.Get()))
			tw.Flush()
		})
	},
}

var smtpCredentialCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create an SMTP credential and print its password once",
	Long: `Create an SMTP credential and print its password once.

The API refuses this while the service is in sandbox mode.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		service, _ := cmd.Flags().GetInt32("service")
		api, err := newAPI()
		if err != nil {
			return err
		}
		body := pidginhost.CredentialCreateRequest{Label: given(cmd, "label", cmd.Flags().GetString)}
		c, r, err := api.EmailServicesSmtpCredentialsCreate(cmd.Context(), service).CredentialCreateRequest(body).Execute()
		if err != nil {
			return secretError("creating SMTP credential", r, err)
		}
		if c == nil {
			return fmt.Errorf("creating SMTP credential: server returned no credential")
		}
		if c.Password == "" {
			return fmt.Errorf("creating SMTP credential: server returned no password for credential %d, delete it and create another", c.Credential.Id)
		}
		return printSecret(cmd, c, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", c.Credential.Id)
			output.PrintRow(tw, "Label:", c.Credential.Label)
			output.PrintRow(tw, "Username:", c.Credential.Username)
			output.PrintRow(tw, "Password:", c.Password)
			tw.Flush()
			fmt.Fprintln(w, "Save the password now, it is not shown again.")
		})
	},
}

var smtpCredentialDeleteCmd = &cobra.Command{
	Use:     "delete <id>",
	Aliases: []string{"revoke", "rm"},
	Short:   "Revoke an SMTP credential",
	Long: `Revoke an SMTP credential.

The login stops working. The credential stays in the list as not active.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remove(cmd, args[0], "SMTP credential",
			"Revoke SMTP credential %d? Programs that use it can no longer send mail.",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*http.Response, error) {
				return api.EmailSmtpCredentialsDestroy(ctx, id).Execute()
			})
	},
}

func init() {
	for _, cmd := range []*cobra.Command{apiCredentialListCmd, smtpCredentialListCmd} {
		cmd.Flags().Int32("service", 0, "Only this email service ID")
	}
	for _, cmd := range []*cobra.Command{apiCredentialCreateCmd, smtpCredentialCreateCmd} {
		cmd.Flags().Int32("service", 0, "Email service ID (required)")
		cmd.Flags().String("label", "", "Label to tell the credential apart")
		_ = cmd.MarkFlagRequired("service")
	}

	apiCredentialCmd.AddCommand(apiCredentialListCmd)
	apiCredentialCmd.AddCommand(apiCredentialGetCmd)
	apiCredentialCmd.AddCommand(apiCredentialCreateCmd)
	apiCredentialCmd.AddCommand(apiCredentialDeleteCmd)

	smtpCredentialCmd.AddCommand(smtpCredentialListCmd)
	smtpCredentialCmd.AddCommand(smtpCredentialGetCmd)
	smtpCredentialCmd.AddCommand(smtpCredentialCreateCmd)
	smtpCredentialCmd.AddCommand(smtpCredentialDeleteCmd)
}
