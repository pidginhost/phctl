package account

import (
	"net/http"
	"strings"
	"testing"

	"github.com/pidginhost/phctl/internal/clitest"
)

const companyJSON = `{"id":7,"name":"Example SRL","cif_vat":"RO123","reg":"J1/1/2020","iban":"","bank":"",` +
	`"contact_name":"","contact_email":"billing@example.com","address":{"id":3,"country":"RO","city":"Cluj",` +
	`"region":"","zipcode":"400001","address":"Str. Exemplu 1","region_fk":12,"locality_fk":34}}`

func TestCompanyCommands(t *testing.T) {
	const list, one = "/api/account/companies/", "/api/account/companies/7/"
	clitest.RunCases(t, Cmd, []clitest.Case{
		{
			Name: "get", Args: []string{"company", "get", "7"}, Reply: companyJSON,
			Want:    clitest.Call{Method: "GET", Path: one},
			WantOut: []string{"Name: Example SRL", "VAT ID: RO123", "Country: RO", "County ID: 12", "Locality ID: 34", "Address: Str. Exemplu 1"},
		},
		{
			Name: "get without address", Args: []string{"company", "get", "7"}, Reply: `{"id":7,"name":"Example SRL"}`,
			Want:    clitest.Call{Method: "GET", Path: one},
			WantOut: []string{"Name: Example SRL", "County ID: <none>"},
		},
		{
			Name: "get null", Args: []string{"company", "get", "7"}, Reply: `null`,
			Want: clitest.Call{Method: "GET", Path: one}, WantErr: "no company",
		},
		{
			Name: "get another company", Args: []string{"company", "get", "7"}, Reply: `{"id":8,"name":"Other"}`,
			Want: clitest.Call{Method: "GET", Path: one}, WantErr: "company 8",
		},
		{
			Name: "create minimal", Code: 201, Reply: companyJSON,
			Args: []string{"company", "create", "--name", "Example SRL", "--country", "us", "--address", "1 Example St"},
			Want: clitest.Call{Method: "POST", Path: list,
				Body: `{"address":{"address":"1 Example St","country":"US"},"name":"Example SRL"}`},
			WantOut: []string{"Company created (ID: 7, Name: Example SRL)"},
		},
		{
			Name: "create with every field", Code: 201, Reply: companyJSON,
			Args: []string{"company", "create", "--name", "Example SRL", "--cif-vat", "ro123", "--reg", "J1/1/2020",
				"--iban", "IBAN1", "--bank", "Bank", "--contact-name", "Ana", "--contact-email", "a@example.com",
				"--country", "RO", "--city", "Cluj", "--region", "CJ", "--zipcode", "400001", "--address", "Str. Exemplu 1",
				"--region-id", "12", "--locality-id", "34"},
			Want: clitest.Call{Method: "POST", Path: list,
				Body: `{"address":{"address":"Str. Exemplu 1","city":"Cluj","country":"RO","locality_fk":34,"region":"CJ","region_fk":12,"zipcode":"400001"},` +
					`"bank":"Bank","cif_vat":"RO123","contact_email":"a@example.com","contact_name":"Ana","iban":"IBAN1","name":"Example SRL","reg":"J1/1/2020"}`},
			WantOut: []string{"Company created"},
		},
		{
			Name: "create refused", Code: 400, Reply: `{"cif_vat":["Invalid CIF code."]}`,
			Args:    []string{"company", "create", "--name", "X", "--country", "RO", "--address", "Y"},
			Want:    clitest.Call{Method: "POST", Path: list, Body: `{"address":{"address":"Y","country":"RO"},"name":"X"}`},
			WantErr: "Invalid CIF code.",
		},
		{
			Name: "create null", Code: 201, Reply: `null`,
			Args:    []string{"company", "create", "--name", "X", "--country", "US", "--address", "Y"},
			Want:    clitest.Call{Method: "POST", Path: list, Body: `{"address":{"address":"Y","country":"US"},"name":"X"}`},
			WantErr: "no company",
		},
		{
			Name: "update one field", Args: []string{"company", "update", "7", "--reg", " J1/1/2020 "}, Reply: companyJSON,
			Want:    clitest.Call{Method: "PATCH", Path: one, Body: `{"reg":" J1/1/2020 "}`},
			WantOut: []string{"Company 7 updated."},
		},
		{
			Name: "update clears a field", Args: []string{"company", "update", "7", "--iban", ""}, Reply: companyJSON,
			Want:    clitest.Call{Method: "PATCH", Path: one, Body: `{"iban":""}`},
			WantOut: []string{"Company 7 updated."},
		},
		{
			Name: "update not stored", Args: []string{"company", "update", "7", "--name", "New"}, Reply: companyJSON,
			Want: clitest.Call{Method: "PATCH", Path: one, Body: `{"name":"New"}`}, WantErr: "--name was not saved",
		},
		{
			Name: "update null", Args: []string{"company", "update", "7", "--name", "New"}, Reply: `null`,
			Want: clitest.Call{Method: "PATCH", Path: one, Body: `{"name":"New"}`}, WantErr: "no company",
		},
		{
			Name: "update whole address", Args: []string{"company", "update", "7", "-f", "--country", "RO", "--address", "Str. Exemplu 1", "--region-id", "12", "--locality-id", "34"},
			Reply:   companyJSON,
			Want:    clitest.Call{Method: "PATCH", Path: one, Body: `{"address":{"address":"Str. Exemplu 1","country":"RO","locality_fk":34,"region_fk":12}}`},
			WantOut: []string{"Company 7 updated."},
		},
		{
			Name: "delete", Args: []string{"company", "delete", "7", "-f"}, Code: 204,
			Want: clitest.Call{Method: "DELETE", Path: one},
		},
	})
}

// The request model cannot leave out the country or the street, so a partial
// address edit has to send the stored ones back instead of blanks.
func TestCompanyUpdateKeepsUnchangedAddressParts(t *testing.T) {
	reply := func(c clitest.Call) (int, string) {
		if c.Method == http.MethodGet {
			return 200, companyJSON
		}
		return 200, strings.Replace(companyJSON, "400001", "400002", 1)
	}
	calls, _, _, err := clitest.Run(t, Cmd, "", reply, "company", "update", "7", "--zipcode", "400002", "--clear-region-ids")
	if err != nil {
		t.Fatal(err)
	}
	want := `{"address":{"address":"Str. Exemplu 1","country":"RO","locality_fk":null,"region_fk":null,"zipcode":"400002"}}`
	if len(calls) != 2 || calls[0].Method != "GET" || calls[1].Method != "PATCH" || calls[1].Body != want {
		t.Fatalf("calls = %+v, want a GET and a PATCH of %s", calls, want)
	}
}

func TestCompanyRefusesBeforeAnyRequest(t *testing.T) {
	clitest.Refused(t, Cmd, []string{"company", "update", "7"}, "nothing to update")
	clitest.Refused(t, Cmd, []string{"company", "update", "7", "--cif-vat", "RO1"}, "VAT")
	clitest.Refused(t, Cmd, []string{"company", "update", "7", "--country", "US"}, "VAT")
	clitest.Refused(t, Cmd, []string{"company", "update", "7", "--region-id", "1", "--clear-region-ids"}, "clear-region-ids")
	clitest.Refused(t, Cmd, []string{"company", "update", "x", "--name", "New"}, "invalid ID")
	clitest.Refused(t, Cmd, []string{"company", "delete", "7"}, "Delete company 7?")
	clitest.Refused(t, Cmd, []string{"company", "create", "--name", "X"}, "required flag")
}
