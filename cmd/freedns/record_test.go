package freedns

import (
	"testing"

	"github.com/pidginhost/phctl/internal/clitest"
)

func TestRecordCreateEveryType(t *testing.T) {
	const added = `{"message":"Record added successfully."}`
	var cases []clitest.Case
	for _, tc := range []struct {
		name string
		args []string
		body string
	}{
		{"A", []string{"--type", "A", "--address", "192.0.2.1"}, `{"address":"192.0.2.1","name":"www","ttl":3600,"type":"A"}`},
		{"AAAA", []string{"--type", "AAAA", "--address", "2001:db8::1"}, `{"address":"2001:db8::1","name":"www","ttl":3600,"type":"AAAA"}`},
		{"CNAME", []string{"--type", "CNAME", "--cname", "example.com"}, `{"cname":"example.com","name":"www","ttl":3600,"type":"CNAME"}`},
		{"MX", []string{"--type", "MX", "--exchange", "mx.example.com", "--preference", "0"},
			`{"exchange":"mx.example.com","name":"www","preference":0,"ttl":3600,"type":"MX"}`},
		{"SRV", []string{"--type", "SRV", "--target", "sip.example.com", "--priority", "0", "--weight", "5", "--port", "5060"},
			`{"name":"www","port":5060,"priority":0,"target":"sip.example.com","ttl":3600,"type":"SRV","weight":5}`},
		{"TXT", []string{"--type", "TXT", "--txtdata", "v=spf1 -all"}, `{"name":"www","ttl":3600,"txtdata":"v=spf1 -all","type":"TXT","unencoded":"1"}`},
		{"TXT encoded", []string{"--type", "TXT", "--txtdata", "x", "--unencoded", "0"}, `{"name":"www","ttl":3600,"txtdata":"x","type":"TXT","unencoded":"0"}`},
		{"CAA", []string{"--type", "CAA", "--flag", "0", "--tag", "issue", "--value", "ca.example.com"},
			`{"flag":0,"name":"www","tag":"issue","ttl":3600,"type":"TYPE257","value":"ca.example.com"}`},
	} {
		cases = append(cases, clitest.Case{
			Name:    tc.name,
			Args:    append([]string{"record", "create", "--domain", "example.com", "--source", "internal", "--name", "www"}, tc.args...),
			Code:    201,
			Reply:   added,
			Want:    clitest.Call{Method: "POST", Path: "/api/freedns/dns/add-record/", Query: "domain=example.com&source=internal", Body: tc.body},
			WantOut: []string{"Record created: Record added successfully."},
		})
	}
	clitest.RunCases(t, Cmd, cases)
}

func TestRecordUpdate(t *testing.T) {
	args := []string{"record", "update", "--line", "12", "--domain", "example.com", "--source", "internal",
		"--name", "www", "--type", "A", "--ttl", "300", "--address", "192.0.2.2"}
	force := append(append([]string{}, args...), "-f")
	want := clitest.Call{Method: "POST", Path: "/api/freedns/dns/add-record/", Query: "domain=example.com&source=internal",
		Body: `{"address":"192.0.2.2","line":12,"name":"www","ttl":300,"type":"A"}`}
	const saved = `{"message":"Record saved successfully.","record":{"Line":12,"name":"www","ttl":300,"type":"A","address":"192.0.2.2"}}`
	clitest.RunCases(t, Cmd, []clitest.Case{
		{Name: "saved", Args: force, Want: want, Reply: saved, WantOut: []string{"Record line 12 updated: Record saved successfully."}},
		{Name: "added instead", Args: force, Want: want, Code: 201, Reply: `{"message":"Record added successfully."}`, WantErr: "did not confirm"},
		{Name: "refused", Args: force, Want: want, Code: 400, Reply: `{"message":"Invalid record."}`, WantErr: "Invalid record."},
		{Name: "null", Args: force, Want: want, Reply: `null`, WantErr: "did not confirm"},
	})
	clitest.Refused(t, Cmd, args, "Replace record line 12 of example.com")
	// Without --ttl the edit would silently reset the record to the default.
	clitest.Refused(t, Cmd, []string{"record", "update", "--line", "12", "--domain", "example.com", "--source", "internal", "--name", "www", "--type", "A"}, "ttl")
}
