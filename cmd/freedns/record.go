package freedns

import (
	"fmt"
	"strings"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
)

// recordFlags adds the flags that describe a record. Create and update share
// them because the API replaces the whole record on an edit.
func recordFlags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.StringVar(&recordCreateDomain, "domain", "", "Domain name (required)")
	f.StringVar(&recordCreateSource, "source", "", "Source: internal or external (required)")
	f.StringVar(&recordType, "type", "", "Record type: A, AAAA, CNAME, MX, TXT, SRV, CAA (required)")
	f.StringVar(&recordName, "name", "", "Record name (required)")
	f.Int32Var(&recordTTL, "ttl", 3600, "TTL in seconds")
	f.StringVar(&recordAddress, "address", "", "IP address (A, AAAA)")
	f.String("cname", "", "Target hostname (CNAME)")
	f.String("exchange", "", "Mail server (MX)")
	f.Int32("preference", 0, "Mail server preference, lowest first (MX)")
	f.String("txtdata", "", "Text (TXT)")
	f.String("unencoded", "", "1 when --txtdata is plain text, 0 when it is already in zone file format (TXT, default 1)")
	f.String("target", "", "Target hostname (SRV)")
	f.Int32("priority", 0, "Priority, lowest first (SRV)")
	f.Int32("weight", 0, "Weight between equal priorities (SRV)")
	f.Int32("port", 0, "Port (SRV)")
	f.Int32("flag", 0, "Flag, 0 or 128 for critical (CAA)")
	f.String("tag", "", "Tag: issue, issuewild or iodef (CAA)")
	f.String("value", "", "Certificate authority or contact (CAA)")
	for _, name := range []string{"domain", "source", "type", "name"} {
		cmd.MarkFlagRequired(name)
	}
}

func recordRequest(flags *pflag.FlagSet) pidginhost.DNSRecordCreateRequest {
	kind := recordType
	if strings.EqualFold(kind, "CAA") {
		kind = "TYPE257" // the only name the API takes for CAA
	}
	body := *pidginhost.NewDNSRecordCreateRequest(recordName, recordTTL, pidginhost.DNSRecordCreateTypeEnum(kind))
	if recordAddress != "" {
		body.Address = &recordAddress
	}
	body.Cname = cmdutil.GivenString(flags, "cname")
	body.Exchange = cmdutil.GivenString(flags, "exchange")
	body.Preference = cmdutil.GivenInt32(flags, "preference")
	body.Txtdata = cmdutil.GivenString(flags, "txtdata")
	body.Unencoded = cmdutil.GivenString(flags, "unencoded")
	if body.Txtdata != nil && body.Unencoded == nil {
		body.SetUnencoded("1") // the API refuses a TXT record without it
	}
	body.Target = cmdutil.GivenString(flags, "target")
	body.Priority = cmdutil.GivenInt32(flags, "priority")
	body.Weight = cmdutil.GivenInt32(flags, "weight")
	body.Port = cmdutil.GivenInt32(flags, "port")
	body.Flag = cmdutil.GivenInt32(flags, "flag")
	body.Tag = cmdutil.GivenString(flags, "tag")
	body.Value = cmdutil.GivenString(flags, "value")
	return body
}

var recordUpdateCmd = &cobra.Command{
	Use:   "update",
	Short: "Replace a DNS record",
	Long: "Replace the DNS record on a zone line. Pass every field of the record, not only\n" +
		"the changed ones. Line numbers move when records are added or deleted, so take\n" +
		"the number from a fresh \"phctl freedns record list\".",
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		line, _ := cmd.Flags().GetInt32("line")
		body := recordRequest(cmd.Flags())
		body.SetLine(line)
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(),
			fmt.Sprintf("Replace record line %d of %s with %s %s? Whatever that line holds now is lost.",
				line, recordCreateDomain, recordType, recordName)) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		resp, _, err := c.FreednsAPI.FreednsDnsAddRecordCreate(cmd.Context()).
			Domain(recordCreateDomain).Source(recordCreateSource).DNSRecordCreateRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("updating record", err)
		}
		// The same route adds a record when it does not see a line. Only an edit
		// answers with the saved record.
		if resp == nil || resp.Record == nil || resp.Record.Line != line {
			return fmt.Errorf("updating record: server did not confirm the edit of line %d, check the record list", line)
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp,
			"Record line %d updated: %s\n", line, resp.Message)
	},
}

func init() {
	recordFlags(recordUpdateCmd)
	recordUpdateCmd.Flags().Int32("line", 0, "Line number of the record to replace (required)")
	recordUpdateCmd.MarkFlagRequired("line")
	// Falling back to the default would silently change the record's TTL.
	recordUpdateCmd.MarkFlagRequired("ttl")
	recordUpdateCmd.Flags().Lookup("ttl").Usage = "TTL in seconds (required)"
	recordCmd.AddCommand(recordUpdateCmd)
}
