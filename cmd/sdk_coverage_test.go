package cmd

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	pidginhost "github.com/pidginhost/sdk-go"
)

// The SDK coverage contract
//
// Rule: every operation of the SDK is called by a command, or listed here with
// the reason it is not. An SDK bump that adds an operation fails this test until
// someone decides which of the two it is.
var uncoveredSDKOperations = map[string]string{
	"AccountCompaniesUpdate":                  viaPatch,
	"AccountProfileRetrieve":                  viaRaw,
	"AccountProfileUpdate":                    viaPatch,
	"AccountSessionRetrieve":                  viaRaw,
	"AccountSshKeysUpdate":                    viaPatch,
	"AuthCliSessionCreate":                    viaRaw,
	"AuthCliSessionRetrieve":                  viaRaw,
	"BillingDepositsList":                     viaRaw,
	"BillingDepositsRetrieve":                 viaRaw,
	"BillingFundsList":                        viaRaw,
	"BillingInvoicesList":                     viaRaw,
	"BillingSubscriptionsList":                viaRaw,
	"BillingSubscriptionsRetrieve":            viaRaw,
	"CloudFirewallRulesSetRulesUpdate":        viaPatch,
	"CloudFirewallRulesSetUpdate":             viaPatch,
	"CloudPrivateNetworksUpdate":              viaPatch,
	"CloudServerPackagesByGenerationRetrieve": viaRaw,
	"CloudServersUpdate":                      viaPatch,
	"CloudServersVolumesDestroy":              viaVolumes,
	"CloudServersVolumesPartialUpdate":        viaVolumes,
	"CloudServersVolumesRetrieve":             viaVolumes,
	"CloudServersVolumesUpdate":               viaVolumes,
	"CloudVolumesUpdate":                      viaPatch,
	"DomainDomainCheckAvailabilityRetrieve":   "same answer as the POST that domain check sends",
	"DomainDomainCreate":                      viaRaw,
	"DomainDomainDnsCreate":                   viaRaw,
	"DomainDomainDnsDestroy":                  viaRaw,
	"DomainDomainDnsList":                     viaRaw,
	"DomainDomainList":                        viaRaw,
	"DomainDomainPartialUpdate":               "only sets nameservers, as domain nameservers does",
	"DomainDomainRetrieve":                    viaRaw,
	"DomainDomainUpdate":                      "only sets nameservers, as domain nameservers does",
	"DomainRegistrantsUpdate":                 viaPatch,
	"DomainTldList":                           viaRaw,
	"EmailApiCredentialsCreate":               needsScope,
	"EmailDomainsCreate":                      needsScope,
	"EmailInboundRoutesCreate":                needsScope,
	"EmailSandboxAddressesCreate":             needsScope,
	"EmailServicesPartialUpdate":              "every field is read-only",
	"EmailSmtpCredentialsCreate":              needsScope,
	"EmailSuppressionsCreate":                 needsScope,
	"HostingHostingList":                      viaRaw,
	"HostingHostingRetrieve":                  viaRaw,
	"KubernetesClustersHttproutesUpdate":      viaPatch,
	"KubernetesClustersLbFirewallUpdate":      viaPatch,
	"KubernetesClustersList":                  viaRaw,
	"KubernetesClustersPortForwardsUpdate":    viaPatch,
	"KubernetesClustersResourcePoolsUpdate":   viaPatch,
	"KubernetesClustersRetrieve":              viaRaw,
	"KubernetesClustersTcproutesUpdate":       viaPatch,
	"KubernetesClustersUdproutesUpdate":       viaPatch,
	"KubernetesClustersUpdate":                viaPatch,
	"SchemaRetrieve":                          "the API description, not a resource",
}

const (
	viaPatch   = "the command sends the PATCH twin"
	viaRaw     = "the command calls the route without the SDK"
	viaVolumes = "same rows as the /cloud/volumes/ routes"
	needsScope = "the API only accepts the create under a service or a domain"
)

func TestEverySDKOperationIsReachable(t *testing.T) {
	var src strings.Builder
	for _, dir := range []string{".", "../internal"} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			b, err := os.ReadFile(path)
			src.Write(b)
			return err
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
	operations := sdkOperations()
	if len(operations) < 300 {
		t.Fatalf("found only %d SDK operations, the lookup is broken", len(operations))
	}
	for _, problem := range sdkCoverageProblems(operations, src.String(), uncoveredSDKOperations) {
		t.Error(problem)
	}
}

func TestSDKCoverageReportsGapsAndStaleEntries(t *testing.T) {
	got := sdkCoverageProblems([]string{"AList", "BGet", "CGet"},
		"c.XAPI.AList(ctx).Execute()", map[string]string{"AList": "raw", "CGet": "raw", "Gone": "raw"})
	want := []string{
		"AList is called now, remove it from uncoveredSDKOperations",
		"BGet has no command",
		"Gone is not an SDK operation, remove it from uncoveredSDKOperations",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("problems = %q, want %q", got, want)
	}
}

// sdkOperations lists the request constructors of every API service. Each
// operation also has an Execute twin, which commands never call directly.
func sdkOperations() []string {
	var names []string
	client := reflect.TypeOf(pidginhost.APIClient{})
	for i := 0; i < client.NumField(); i++ {
		if !strings.HasSuffix(client.Field(i).Name, "API") {
			continue
		}
		service := client.Field(i).Type
		for j := 0; j < service.NumMethod(); j++ {
			if name := service.Method(j).Name; !strings.HasSuffix(name, "Execute") {
				names = append(names, name)
			}
		}
	}
	return names
}

func sdkCoverageProblems(operations []string, src string, uncovered map[string]string) []string {
	called := map[string]bool{}
	for _, m := range regexp.MustCompile(`\.([A-Z]\w+)`).FindAllStringSubmatch(src, -1) {
		called[m[1]] = true
	}
	known := map[string]bool{}
	var problems []string
	for _, name := range operations {
		known[name] = true
		_, listed := uncovered[name]
		switch {
		case called[name] && listed:
			problems = append(problems, name+" is called now, remove it from uncoveredSDKOperations")
		case !called[name] && !listed:
			problems = append(problems, name+" has no command")
		}
	}
	for name := range uncovered {
		if !known[name] {
			problems = append(problems, name+" is not an SDK operation, remove it from uncoveredSDKOperations")
		}
	}
	sort.Strings(problems)
	return problems
}
