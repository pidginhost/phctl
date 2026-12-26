package account

import (
	"fmt"
	"io"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

var profileUpdateCmd = &cobra.Command{
	Use:   "update",
	Short: "Change the account holder's name or phone",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		body := pidginhost.PatchedProfileRequest{
			FirstName: cmdutil.GivenString(cmd.Flags(), "first-name"),
			LastName:  cmdutil.GivenString(cmd.Flags(), "last-name"),
			Phone:     cmdutil.GivenString(cmd.Flags(), "phone"),
		}
		if body == (pidginhost.PatchedProfileRequest{}) {
			return fmt.Errorf("nothing to update: pass --first-name, --last-name or --phone")
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		p, _, err := c.AccountAPI.AccountProfilePartialUpdate(cmd.Context()).PatchedProfileRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("updating profile", err)
		}
		if p == nil {
			return fmt.Errorf("updating profile: server returned no profile")
		}
		// The phone is not compared: the API rewrites it in international format.
		if err := checkStored("updating profile",
			storedField{"first-name", body.FirstName, p.FirstName},
			storedField{"last-name", body.LastName, p.LastName}); err != nil {
			return err
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), p,
			"Profile updated (Name: %s %s, Phone: %s)\n", p.FirstName, p.LastName, p.Phone)
	},
}

var sshKeyGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get an SSH key",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		key, _, err := c.AccountAPI.AccountSshKeysRetrieve(cmd.Context(), args[0]).Execute()
		if err != nil {
			return cmdutil.APIError("getting SSH key", err)
		}
		if key == nil {
			return fmt.Errorf("getting SSH key %s: server returned no key", args[0])
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), key, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", key.Id)
			output.PrintRow(tw, "Alias:", output.Pstr(key.Alias))
			output.PrintRow(tw, "Fingerprint:", key.Fingerprint)
			output.PrintRow(tw, "Key:", key.Key)
			tw.Flush()
		})
	},
}

var sshKeyRenameCmd = &cobra.Command{
	Use:   "rename <id>",
	Short: "Change an SSH key's alias",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		body := pidginhost.PatchedSSHKeyUpdateRequest{Alias: cmdutil.GivenString(cmd.Flags(), "alias")}
		key, _, err := c.AccountAPI.AccountSshKeysPartialUpdate(cmd.Context(), args[0]).PatchedSSHKeyUpdateRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("renaming SSH key", err)
		}
		if key == nil {
			return fmt.Errorf("renaming SSH key %s: server returned no key", args[0])
		}
		if err := checkStored("renaming SSH key", storedField{"alias", body.Alias, key.GetAlias()}); err != nil {
			return err
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), key,
			"SSH key %d renamed to %s.\n", key.Id, key.GetAlias())
	},
}

func init() {
	profileUpdateCmd.Flags().String("first-name", "", "First name")
	profileUpdateCmd.Flags().String("last-name", "", "Last name")
	profileUpdateCmd.Flags().String("phone", "", "Phone number")
	profileCmd.AddCommand(profileUpdateCmd)

	sshKeyRenameCmd.Flags().String("alias", "", "New alias (required)")
	sshKeyRenameCmd.MarkFlagRequired("alias")
	sshKeyCmd.AddCommand(sshKeyGetCmd, sshKeyRenameCmd)
}
