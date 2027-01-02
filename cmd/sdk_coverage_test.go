package cmd

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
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
	"AccountCompaniesUpdate":                    viaPatch,
	"AccountProfileRetrieve":                    viaRaw,
	"AccountProfileUpdate":                      viaPatch,
	"AccountSessionRetrieve":                    viaRaw,
	"AccountSshKeysUpdate":                      viaPatch,
	"AuthCliSessionCreate":                      viaRaw,
	"AuthCliSessionRetrieve":                    viaRaw,
	"BillingDepositsList":                       viaRaw,
	"BillingDepositsRetrieve":                   viaRaw,
	"BillingFundsList":                          viaRaw,
	"BillingInvoicesList":                       viaRaw,
	"BillingSubscriptionsList":                  viaRaw,
	"BillingSubscriptionsRetrieve":              viaRaw,
	"CloudFirewallRulesSetRulesUpdate":          viaPatch,
	"CloudFirewallRulesSetUpdate":               viaPatch,
	"CloudPrivateNetworksUpdate":                viaPatch,
	"CloudServerPackagesByGenerationRetrieve":   viaRaw,
	"CloudServersUpdate":                        viaPatch,
	"CloudServersVolumesDestroy":                viaVolumes,
	"CloudServersVolumesPartialUpdate":          viaVolumes,
	"CloudServersVolumesRetrieve":               viaVolumes,
	"CloudServersVolumesUpdate":                 viaVolumes,
	"CloudVolumesUpdate":                        viaPatch,
	"DomainDomainCheckAvailabilityRetrieve":     "same answer as the POST that domain check sends",
	"DomainDomainDnsCreate":                     viaRaw,
	"DomainDomainDnsDestroy":                    viaRaw,
	"DomainDomainDnsList":                       viaRaw,
	"DomainDomainList":                          viaRaw,
	"DomainDomainPartialUpdate":                 "only sets nameservers, as domain nameservers does",
	"DomainDomainRetrieve":                      viaRaw,
	"DomainDomainUpdate":                        "only sets nameservers, as domain nameservers does",
	"DomainRegistrantsUpdate":                   viaPatch,
	"DomainTldList":                             viaRaw,
	"EmailApiCredentialsCreate":                 needsScope,
	"EmailDomainsCreate":                        needsScope,
	"EmailSandboxAddressesCreate":               needsScope,
	"EmailServicesPartialUpdate":                "every field is read-only",
	"EmailSmtpCredentialsCreate":                needsScope,
	"EmailSuppressionsCreate":                   needsScope,
	"FreednsDnsAddDomainCreate":                 notOpenYet,
	"FreednsDnsExternalDomainsList":             notOpenYet,
	"FreednsDnsRemoveDomainCreate":              notOpenYet,
	"HostingHostingList":                        viaRaw,
	"HostingHostingRetrieve":                    viaRaw,
	"HostingHostingRevisionsRetrieve":           viaRaw,
	"HostingHostingRevisionsUpdate":             viaRaw,
	"HostingHostingSitesCreate":                 viaRaw,
	"HostingHostingSitesDeploysCreate":          viaRaw,
	"HostingHostingSitesDeploysRetrieve":        viaRaw,
	"HostingHostingSitesDestroy":                viaRaw,
	"HostingHostingSitesInventoryCreate":        viaRaw,
	"HostingHostingSitesList":                   viaRaw,
	"HostingHostingSitesNamesCreate":            viaRaw,
	"HostingHostingSitesNamesDestroy":           viaRaw,
	"HostingHostingSitesNamesList":              viaRaw,
	"HostingHostingSitesNamesProveCreate":       viaRaw,
	"HostingHostingSitesPartialUpdate":          viaRaw,
	"HostingHostingSitesReleasesActivateCreate": viaRaw,
	"HostingHostingSitesReleasesDestroy":        viaRaw,
	"HostingHostingSitesReleasesList":           viaRaw,
	"HostingHostingSitesRetrieve":               viaRaw,
	"HostingHostingSitesTokensCreate":           viaRaw,
	"HostingHostingSitesTokensDestroy":          viaRaw,
	"HostingHostingSitesTokensList":             viaRaw,
	"KubernetesClustersHttproutesUpdate":        viaPatch,
	"KubernetesClustersLbFirewallUpdate":        viaPatch,
	"KubernetesClustersList":                    viaRaw,
	"KubernetesClustersPortForwardsUpdate":      viaPatch,
	"KubernetesClustersResourcePoolsUpdate":     viaPatch,
	"KubernetesClustersRetrieve":                viaRaw,
	"KubernetesClustersTcproutesUpdate":         viaPatch,
	"KubernetesClustersUdproutesUpdate":         viaPatch,
	"KubernetesClustersUpdate":                  viaPatch,
	"SchemaRetrieve":                            "the API description, not a resource",
}

const (
	viaPatch   = "the command sends the PATCH twin"
	viaRaw     = "the command calls the route without the SDK"
	viaVolumes = "same rows as the /cloud/volumes/ routes"
	notOpenYet = "the API refuses it until FreeDNS opens for domains registered elsewhere"
	needsScope = "the API only accepts the create under a service or a domain"
)

func TestEverySDKOperationIsReachable(t *testing.T) {
	called := map[string]bool{}
	for _, dir := range []string{".", "../internal"} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			return collectSDKCalls(path, nil, called)
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
	operations := sdkOperations()
	if len(operations) < 300 {
		t.Fatalf("found only %d SDK operations, the lookup is broken", len(operations))
	}
	for _, problem := range sdkCoverageProblems(operations, called, uncoveredSDKOperations) {
		t.Error(problem)
	}
}

func TestSDKCoverageReportsGapsAndStaleEntries(t *testing.T) {
	called := map[string]bool{}
	const fixture = `package fixture
func run() {
	c.XAPI.AList(ctx).Execute()
	// c.XAPI.BGet(ctx).Execute()
	_ = "c.XAPI.BGet(ctx)"
	_ = c.XAPI.BGet
}`
	if err := collectSDKCalls("fixture.go", fixture, called); err != nil {
		t.Fatal(err)
	}
	got := sdkCoverageProblems([]string{"AList", "BGet", "CGet"}, called, map[string]string{"AList": "raw", "CGet": "raw", "Gone": "raw"})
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

// Count selector calls only. Comments, strings and unused method values
// cannot satisfy the contract.
func collectSDKCalls(path string, src any, called map[string]bool) error {
	file, err := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				called[sel.Sel.Name] = true
			}
		}
		return true
	})
	return nil
}

func sdkCoverageProblems(operations []string, called map[string]bool, uncovered map[string]string) []string {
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
