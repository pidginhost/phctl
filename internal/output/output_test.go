package output

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	pidginhost "github.com/pidginhost/sdk-go"
	"gopkg.in/yaml.v3"
)

func TestParseFormat(t *testing.T) {
	tests := []struct {
		input string
		want  Format
	}{
		{"json", FormatJSON},
		{"JSON", FormatJSON},
		{"Json", FormatJSON},
		{"yaml", FormatYAML},
		{"YAML", FormatYAML},
		{"Yaml", FormatYAML},
		{"table", FormatTable},
		{"TABLE", FormatTable},
		{"", FormatTable},
		{"unknown", FormatTable},
		{"csv", FormatTable},
	}

	for _, tt := range tests {
		got := ParseFormat(tt.input)
		if got != tt.want {
			t.Errorf("ParseFormat(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestIsValidFormat(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"table", true},
		{"TABLE", true},
		{"json", true},
		{"yaml", true},
		{"csv", false},
		{"unknown", false},
		{"", false},
	}

	for _, tt := range tests {
		if got := IsValidFormat(tt.input); got != tt.want {
			t.Errorf("IsValidFormat(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestPstr(t *testing.T) {
	s := "hello"
	if got := Pstr(&s); got != "hello" {
		t.Errorf("Pstr(&%q) = %q, want %q", s, got, "hello")
	}
	if got := Pstr[string](nil); got != "<none>" {
		t.Errorf("Pstr(nil) = %q, want %q", got, "<none>")
	}
	n := 42
	if got := Pstr(&n); got != "42" {
		t.Errorf("Pstr(&42) = %q, want %q", got, "42")
	}
	b := true
	if got := Pstr(&b); got != "true" {
		t.Errorf("Pstr(&true) = %q, want %q", got, "true")
	}
	if got := Pstr[int](nil); got != "<none>" {
		t.Errorf("Pstr[int](nil) = %q, want %q", got, "<none>")
	}
}

func TestNewTabWriter(t *testing.T) {
	var buf bytes.Buffer
	tw := NewTabWriter(&buf)
	if tw == nil {
		t.Fatal("NewTabWriter returned nil")
	}
	PrintRow(tw, "A", "B")
	PrintRow(tw, "hello", "world")
	tw.Flush()

	out := buf.String()
	if !strings.Contains(out, "A") || !strings.Contains(out, "B") {
		t.Errorf("expected header, got: %q", out)
	}
	if !strings.Contains(out, "hello") || !strings.Contains(out, "world") {
		t.Errorf("expected data, got: %q", out)
	}
}

func TestPrintRow(t *testing.T) {
	var buf bytes.Buffer
	tw := NewTabWriter(&buf)
	PrintRow(tw, "id", 42, true)
	tw.Flush()

	out := buf.String()
	for _, want := range []string{"id", "42", "true"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in output, got: %q", want, out)
		}
	}
}

func TestPrintRowTabSeparated(t *testing.T) {
	var buf bytes.Buffer
	tw := NewTabWriter(&buf)
	PrintRow(tw, "col1", "col2", "col3")
	tw.Flush()

	out := buf.String()
	// After tab writer flushes, columns should be separated by spaces
	if !strings.Contains(out, "col1") || !strings.Contains(out, "col3") {
		t.Errorf("expected all columns, got: %q", out)
	}
}

func TestPrintJSON(t *testing.T) {
	data := map[string]string{"key": "value"}
	var buf bytes.Buffer
	if err := Print(&buf, FormatJSON, data, nil); err != nil {
		t.Fatalf("Print JSON error: %v", err)
	}
	out := buf.String()

	var got map[string]string
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not valid JSON: %v\noutput: %q", err, out)
	}
	if got["key"] != "value" {
		t.Errorf("key = %q, want %q", got["key"], "value")
	}
}

func TestPrintYAML(t *testing.T) {
	data := map[string]string{"name": "test"}
	var buf bytes.Buffer
	if err := Print(&buf, FormatYAML, data, nil); err != nil {
		t.Fatalf("Print YAML error: %v", err)
	}
	out := buf.String()

	var got map[string]string
	if err := yaml.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not valid YAML: %v\noutput: %q", err, out)
	}
	if got["name"] != "test" {
		t.Errorf("name = %q, want %q", got["name"], "test")
	}
}

// YAML is the JSON document in another notation: same keys, order and digits.
func TestPrintYAMLMatchesJSON(t *testing.T) {
	osName := "Debian 13"
	data := struct {
		NextInvoice string                    `json:"next_invoice"`
		Price       json.Number               `json:"price"`
		OsName      pidginhost.NullableString `json:"os_name"`
		Billing     pidginhost.NullableString `json:"billing"`
		Ips         []string                  `json:"ips"`
		Flags       map[string]bool           `json:"flags"`
		Nodes       []map[string]int64        `json:"nodes"`
		Hidden      string                    `json:"-"`
		Note        string                    `json:"note,omitempty"`
	}{
		NextInvoice: "2027-01-01", Price: "42.50", OsName: *pidginhost.NewNullableString(&osName),
		Ips: []string{}, Flags: map[string]bool{}, Hidden: "secret",
		Nodes: []map[string]int64{{"id": 9007199254740993, "size": 2}},
	}
	want := `next_invoice: "2027-01-01"
price: 42.50
os_name: Debian 13
billing: null
ips: []
flags: {}
nodes:
  - id: 9007199254740993
    size: 2
`
	var buf bytes.Buffer
	if err := Print(&buf, FormatYAML, data, nil); err != nil {
		t.Fatal(err)
	}
	if buf.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", buf.String(), want)
	}
}

// Text that looks like another type, or needs escaping, is still that text.
func TestPrintYAMLKeepsStrings(t *testing.T) {
	for _, s := range []string{"", "yes", "null", "~", "123", "1.5", "0x10", "1:20", "2027-01-01", "- a", "a: b", "# a", "<&>",
		"<<", "=", "\n", "\n\n", "\nfirst\nsecond", "\tindented\n", "a\n\tb", "a\r\nb", "\u2028line\u2029",
		"a\nb\n", "\ta ", `a\/b"`, "\x7f\x01", "\xc2\x85", "\xf0\x9f\x98\x80", strings.Repeat("long ", 300)} {
		var buf bytes.Buffer
		if err := Print(&buf, FormatYAML, map[string]string{s: s}, nil); err != nil {
			t.Errorf("%q: %v", s, err)
			continue
		}
		var got map[string]any
		if err := yaml.Unmarshal(buf.Bytes(), &got); err != nil || got[s] != any(s) {
			t.Errorf("%q became %#v (%v):\n%s", s, got, err, buf.String())
		}
	}
	// Older parsers also recognize booleans, base-60 numbers and the value key.
	for _, s := range []string{"yes", "OFF", "n", "1:20", "=", "1e999", "2027-01-01 01:02:03+00:00"} {
		var buf bytes.Buffer
		if err := Print(&buf, FormatYAML, []string{s}, nil); err != nil || buf.String() != "- \""+s+"\"\n" {
			t.Errorf("%q = %q (%v), want it quoted", s, buf.String(), err)
		}
	}
}

func TestPrintYAMLStaysReadable(t *testing.T) {
	data := map[string]string{"id": "3fa85f64", "ip": "192.0.2.10", "message": "Hello,\n\nit works."}
	want := "id: 3fa85f64\nip: 192.0.2.10\nmessage: |-\n  Hello,\n\n  it works.\n"
	var buf bytes.Buffer
	if err := Print(&buf, FormatYAML, data, nil); err != nil || buf.String() != want {
		t.Errorf("got (%v):\n%s\nwant:\n%s", err, buf.String(), want)
	}
}

func TestPrintYAMLNumberTypes(t *testing.T) {
	// Inspect tags and digits without rounding the numbers through float64.
	for _, tc := range []struct{ number, tag string }{
		{"18446744073709551616", "!!int"},
		{"-9223372036854775809", "!!int"},
		{"1e999", "!!float"},
		{"1.2300e-10", "!!float"},
	} {
		var buf bytes.Buffer
		if err := Print(&buf, FormatYAML, json.Number(tc.number), nil); err != nil {
			t.Fatal(err)
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(buf.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		if scalar := doc.Content[0]; scalar.Tag != tc.tag || scalar.Value != tc.number {
			t.Errorf("got %s %q, want %s %q", scalar.Tag, scalar.Value, tc.tag, tc.number)
		}
	}
}

func TestPrintYAMLScientificNotation(t *testing.T) {
	// YAML 1.1 readers can treat an exponent without a decimal point as text.
	var buf bytes.Buffer
	if err := Print(&buf, FormatYAML, []any{json.Number("1e+20"), "1e+20"}, nil); err != nil {
		t.Fatal(err)
	}
	if want := "- !!float 1e+20\n- \"1e+20\"\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestPrintYAMLErrors(t *testing.T) {
	var buf bytes.Buffer
	err := Print(&buf, FormatYAML, []any{1, json.Number("invalid")}, nil)
	if err == nil || !strings.Contains(err.Error(), "encoding YAML") || buf.Len() != 0 {
		t.Errorf("invalid number produced %q and error %v", buf.String(), err)
	}

	reader, writer := io.Pipe()
	_ = reader.Close()
	if err := Print(writer, FormatYAML, true, nil); err == nil {
		t.Error("expected a write error on a closed pipe")
	}
	_ = writer.Close()
}

func TestPrintTable(t *testing.T) {
	called := false
	var buf bytes.Buffer
	if err := Print(&buf, FormatTable, nil, func(w io.Writer) {
		called = true
		_, _ = w.Write([]byte("table output\n"))
	}); err != nil {
		t.Fatalf("Print table error: %v", err)
	}
	out := buf.String()

	if !called {
		t.Error("table function was not called")
	}
	if !strings.Contains(out, "table output") {
		t.Errorf("expected table output, got: %q", out)
	}
}

func TestPrintJSONSlice(t *testing.T) {
	data := []string{"a", "b", "c"}
	var buf bytes.Buffer
	if err := Print(&buf, FormatJSON, data, nil); err != nil {
		t.Fatalf("Print JSON error: %v", err)
	}
	out := buf.String()

	var got []string
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not valid JSON: %v", err)
	}
	if len(got) != 3 {
		t.Errorf("got %d items, want 3", len(got))
	}
}

func TestPrintJSONIndented(t *testing.T) {
	data := map[string]int{"x": 1}
	var buf bytes.Buffer
	_ = Print(&buf, FormatJSON, data, nil)
	out := buf.String()

	// Should be indented with 2 spaces
	if !strings.Contains(out, "  ") {
		t.Errorf("JSON output should be indented, got: %q", out)
	}
}

func TestResult(t *testing.T) {
	type payload struct {
		ID int `json:"id"`
	}
	data := payload{ID: 123}

	t.Run("table mode writes the human message", func(t *testing.T) {
		var buf bytes.Buffer
		if err := Result(&buf, FormatTable, data, "Server created (ID: %d)\n", data.ID); err != nil {
			t.Fatalf("Result: %v", err)
		}
		if got, want := buf.String(), "Server created (ID: 123)\n"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("json mode encodes the payload", func(t *testing.T) {
		var buf bytes.Buffer
		if err := Result(&buf, FormatJSON, data, "Server created (ID: %d)\n", data.ID); err != nil {
			t.Fatalf("Result: %v", err)
		}
		var decoded payload
		if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
			t.Fatalf("output is not valid JSON (%v): %q", err, buf.String())
		}
		if decoded.ID != 123 {
			t.Errorf("decoded ID = %d, want 123", decoded.ID)
		}
		if strings.Contains(buf.String(), "Server created") {
			t.Errorf("human message leaked into JSON output: %q", buf.String())
		}
	})

	t.Run("yaml mode encodes the payload", func(t *testing.T) {
		var buf bytes.Buffer
		if err := Result(&buf, FormatYAML, data, "Server created (ID: %d)\n", data.ID); err != nil {
			t.Fatalf("Result: %v", err)
		}
		var decoded map[string]any
		if err := yaml.Unmarshal(buf.Bytes(), &decoded); err != nil {
			t.Fatalf("output is not valid YAML (%v): %q", err, buf.String())
		}
		if strings.Contains(buf.String(), "Server created") {
			t.Errorf("human message leaked into YAML output: %q", buf.String())
		}
	})
}
