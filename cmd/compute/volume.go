package compute

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
)

var volumeCmd = &cobra.Command{
	Use:     "volume",
	Aliases: []string{"vol"},
	Short:   "Manage storage volumes",
	Args:    cobra.NoArgs,
}

var volumeListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all volumes, or one server's with --server",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		var resp []pidginhost.Volume
		if server := cmdutil.GivenInt32(cmd.Flags(), "server"); server != nil {
			resp, _, err = c.CloudAPI.CloudServersVolumesList(cmd.Context(), strconv.Itoa(int(*server))).Execute()
		} else {
			resp, _, err = c.CloudAPI.CloudVolumesList(cmd.Context()).Execute()
		}
		if err != nil {
			return cmdutil.APIError("listing volumes", err)
		}
		if resp == nil {
			return fmt.Errorf("listing volumes: server returned no volume list")
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, resp, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "ALIAS", "SIZE", "PRODUCT", "ATTACHED", "SERVER")
			for _, v := range resp {
				output.PrintRow(tw, v.Id, output.Pstr(v.Alias), v.Size, v.Product, v.Attached, v.Server)
			}
			tw.Flush()
		})
	},
}

var volumeGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get volume details",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		vol, _, err := c.CloudAPI.CloudVolumesRetrieve(cmd.Context(), id).Execute()
		if err != nil {
			return cmdutil.APIError("getting volume", err)
		}
		if vol == nil {
			return fmt.Errorf("getting volume: server returned no response")
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, vol, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", vol.Id)
			output.PrintRow(tw, "Alias:", output.Pstr(vol.Alias))
			output.PrintRow(tw, "Size:", vol.Size)
			output.PrintRow(tw, "Product:", vol.Product)
			output.PrintRow(tw, "Attached:", vol.Attached)
			output.PrintRow(tw, "Server:", vol.Server)
			tw.Flush()
		})
	},
}

var volumeCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a volume and attach it to a server",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		flags := cmd.Flags()
		server, err := flags.GetInt32("server")
		if err != nil {
			return err
		}
		size, err := flags.GetInt32("size")
		if err != nil {
			return err
		}
		product, err := flags.GetString("product")
		if err != nil {
			return err
		}
		alias, err := flags.GetString("alias")
		if err != nil {
			return err
		}
		project, err := flags.GetString("project")
		if err != nil {
			return err
		}
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(),
			fmt.Sprintf("Create a %d GB volume of product %q on server %d? This is a paid resource.", size, product, server)) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		body := pidginhost.NewVolumeRequest(size, product)
		if alias != "" {
			body.SetAlias(alias)
		}
		if project != "" {
			body.SetProject(project)
		}
		vol, _, err := c.CloudAPI.CloudServersVolumesCreate(cmd.Context(), strconv.Itoa(int(server))).
			VolumeRequest(*body).Execute()
		if err != nil {
			return cmdutil.APIError("creating volume", err)
		}
		if vol == nil {
			return fmt.Errorf("creating volume: server returned no response")
		}
		if !vol.Attached {
			return fmt.Errorf("creating volume: volume %d was not attached to server %d", vol.Id, server)
		}
		if vol.Size != size {
			return fmt.Errorf("creating volume: requested %d GB, volume %d has %d GB", size, vol.Id, vol.Size)
		}
		// The API trims names and inherits the server's project when blank.
		if alias != "" && vol.GetAlias() != strings.TrimSpace(alias) {
			return fmt.Errorf("creating volume: requested alias %q, volume %d has alias %q", alias, vol.Id, vol.GetAlias())
		}
		if project = strings.TrimSpace(project); project != "" && vol.GetProject() != project {
			return fmt.Errorf("creating volume: requested project %q, volume %d has project %q", project, vol.Id, vol.GetProject())
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), vol,
			"Volume %d created on server %d (%d GB).\n", vol.Id, server, vol.Size)
	},
}

var volumeProductsCmd = &cobra.Command{
	Use:   "products",
	Short: "List the volume types you can create",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		products, err := cmdutil.FetchAll(func(page int32) ([]pidginhost.StorageProduct, bool, error) {
			resp, _, err := c.CloudAPI.CloudStorageProductsList(cmd.Context()).Page(page).Execute()
			if err != nil {
				return nil, false, err
			}
			if resp == nil {
				return nil, false, fmt.Errorf("server returned no response page")
			}
			return resp.Results, resp.Next.Get() != nil, nil
		})
		if err != nil {
			return cmdutil.APIError("listing volume products", err)
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), products, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "NAME", "SLUG", "PRICE", "UNIT", "MIN_SIZE", "MAX_SIZE")
			for _, p := range products {
				output.PrintRow(tw, p.Id, p.Name, p.Slug, p.Price, p.Unit, p.MinSize, p.MaxSize)
			}
			tw.Flush()
		})
	},
}

var volumeProductGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get one volume type",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		p, _, err := c.CloudAPI.CloudStorageProductsRetrieve(cmd.Context(), id).Execute()
		if err != nil {
			return cmdutil.APIError("getting volume product", err)
		}
		if p == nil {
			return fmt.Errorf("getting volume product: server returned no response")
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), p, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", p.Id)
			output.PrintRow(tw, "Name:", p.Name)
			output.PrintRow(tw, "Slug:", p.Slug)
			output.PrintRow(tw, "Price:", p.Price)
			output.PrintRow(tw, "Unit:", p.Unit)
			output.PrintRow(tw, "Min Size:", p.MinSize)
			output.PrintRow(tw, "Max Size:", p.MaxSize)
			tw.Flush()
		})
	},
}

var volumeUpdateCmd = &cobra.Command{
	Use:   "update <id>",
	Short: "Rename a volume, move it to a project or grow it",
	Long: `Rename a volume, move it to a project or grow it.

A volume can only grow, and only while it is attached to a server. The new
size is billed from then on. An empty --alias or --project clears it.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		body := pidginhost.PatchedVolumeUpdateRequest{
			Alias:   cmdutil.GivenString(cmd.Flags(), "alias"),
			Project: cmdutil.GivenString(cmd.Flags(), "project"),
			Size:    cmdutil.GivenInt32(cmd.Flags(), "size"),
		}
		if err := requireChange(body); err != nil {
			return err
		}
		if body.Size != nil && !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(),
			fmt.Sprintf("Grow volume %d to %d GB? The new size is billed and the volume cannot shrink again.", id, *body.Size)) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		vol, _, err := c.CloudAPI.CloudVolumesPartialUpdate(cmd.Context(), id).PatchedVolumeUpdateRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("updating volume", err)
		}
		if vol == nil {
			return fmt.Errorf("updating volume: server returned no response")
		}
		if vol.Id != id {
			return fmt.Errorf("updating volume %d: server returned volume %d", id, vol.Id)
		}
		if err := checkApplied("updating volume", body, vol, "alias", "project"); err != nil {
			return err
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), vol,
			"Volume %d updated (alias: %s, project: %s, %d GB).\n", vol.Id, vol.GetAlias(), vol.GetProject(), vol.Size)
	},
}

var volumeDeleteCmd = &cobra.Command{
	Use:     "delete <id>",
	Aliases: []string{"destroy", "rm"},
	Short:   "Delete a volume",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf("Delete volume %d?", id)) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		_, err = c.CloudAPI.CloudVolumesDestroy(cmd.Context(), id).Execute()
		if err != nil {
			return cmdutil.APIError("deleting volume", err)
		}
		cmd.Printf("Volume %d deleted.\n", id)
		return nil
	},
}

var volumeAttachVM int32

var volumeAttachCmd = &cobra.Command{
	Use:   "attach <volume-id>",
	Short: "Attach a volume to a server",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		body := *pidginhost.NewAttachVolumeRequest(volumeAttachVM)
		resp, _, err := c.CloudAPI.CloudVolumesAttachCreate(cmd.Context(), id).AttachVolumeRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("attaching volume", err)
		}
		if resp == nil {
			return fmt.Errorf("attaching volume %d: server returned no result", id)
		}
		if !resp.Attached {
			return fmt.Errorf("attaching volume %d: server reported it was not attached to server %d", id, volumeAttachVM)
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp,
			"Volume %d attached to server %d.\n", id, volumeAttachVM)
	},
}

var volumeDetachCmd = &cobra.Command{
	Use:   "detach <volume-id>",
	Short: "Detach a volume from its server",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		resp, _, err := c.CloudAPI.CloudVolumesDetachCreate(cmd.Context(), id).Execute()
		if err != nil {
			return cmdutil.APIError("detaching volume", err)
		}
		if resp == nil {
			return fmt.Errorf("detaching volume: server returned no response")
		}
		if !resp.Detached {
			return fmt.Errorf("detaching volume: server did not detach the volume")
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp,
			"Volume detached: %v\n", resp.Detached)
	},
}

func init() {
	volumeAttachCmd.Flags().Int32Var(&volumeAttachVM, "server", 0, "Server ID to attach to (required)")
	volumeAttachCmd.MarkFlagRequired("server")

	volumeCreateCmd.Flags().Int32("server", 0, "Server ID to attach the new volume to (required)")
	volumeCreateCmd.Flags().Int32("size", 0, "Size in GB (required)")
	volumeCreateCmd.Flags().String("product", "", "Volume product ID or slug, see 'volume products' (required)")
	volumeCreateCmd.Flags().String("alias", "", "Volume name")
	volumeCreateCmd.Flags().String("project", "", "Project name")
	for _, name := range []string{"server", "size", "product"} {
		volumeCreateCmd.MarkFlagRequired(name)
	}

	volumeListCmd.Flags().Int32("server", 0, "List only the volumes of this server ID")

	volumeUpdateCmd.Flags().String("alias", "", "New volume name")
	volumeUpdateCmd.Flags().String("project", "", "New project name")
	volumeUpdateCmd.Flags().Int32("size", 0, "New size in GB; it can only grow and is billed")

	volumeProductsCmd.AddCommand(volumeProductGetCmd)

	volumeCmd.AddCommand(volumeListCmd)
	volumeCmd.AddCommand(volumeUpdateCmd)
	volumeCmd.AddCommand(volumeGetCmd)
	volumeCmd.AddCommand(volumeCreateCmd)
	volumeCmd.AddCommand(volumeProductsCmd)
	volumeCmd.AddCommand(volumeDeleteCmd)
	volumeCmd.AddCommand(volumeAttachCmd)
	volumeCmd.AddCommand(volumeDetachCmd)
}
