package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
	"strconv"
	"strings"
	"text/tabwriter"

	"gopkg.in/yaml.v3"
)

type Format string

const (
	FormatTable Format = "table"
	FormatJSON  Format = "json"
	FormatYAML  Format = "yaml"
)

func IsValidFormat(s string) bool {
	switch strings.ToLower(s) {
	case string(FormatTable), string(FormatJSON), string(FormatYAML):
		return true
	default:
		return false
	}
}

func ParseFormat(s string) Format {
	switch strings.ToLower(s) {
	case "json":
		return FormatJSON
	case "yaml":
		return FormatYAML
	default:
		return FormatTable
	}
}

func Print(out io.Writer, format Format, data any, tableFunc func(w io.Writer)) error {
	switch format {
	case FormatJSON:
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(data); err != nil {
			return fmt.Errorf("encoding JSON: %w", err)
		}
	case FormatYAML:
		doc, err := json.Marshal(data)
		if err != nil {
			return fmt.Errorf("encoding YAML: %w", err)
		}
		dec := json.NewDecoder(bytes.NewReader(doc))
		dec.UseNumber()
		node, err := yamlNode(dec)
		if err != nil {
			return fmt.Errorf("encoding YAML: %w", err)
		}
		enc := yaml.NewEncoder(out)
		enc.SetIndent(2)
		if err := enc.Encode(node); err != nil {
			return fmt.Errorf("encoding YAML: %w", err)
		}
	default:
		tableFunc(out)
	}
	return nil
}

// yamlNode reads the next JSON value as YAML. Only encoding/json knows the SDK
// models: encoded directly, yaml.v3 renames their keys and prints every
// nullable field as {}.
func yamlNode(dec *json.Decoder) (*yaml.Node, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	node := &yaml.Node{Kind: yaml.ScalarNode}
	switch v := tok.(type) {
	case nil:
		node.Value = "null"
	case bool:
		node.Value = strconv.FormatBool(v)
	case string:
		// Node.Encode reparses a standalone YAML document, which can lose
		// leading line breaks or interpret a literal "<<" as a merge key.
		node.SetString(v)
		if quoteYAMLString(v) {
			node.Style = yaml.DoubleQuotedStyle
		}
	case json.Number:
		node.Value = v.String()
		// yaml.v3 omits redundant tags. Keep the type even when the
		// number is outside the range of its implicit resolver.
		switch {
		case strings.ContainsAny(node.Value, "eE"):
			// Some YAML 1.1 readers otherwise treat exponents as text.
			node.Tag = "!!float"
			node.Style = yaml.TaggedStyle
		case strings.Contains(node.Value, "."):
			node.Tag = "!!float"
		default:
			node.Tag = "!!int"
		}
	case json.Delim:
		node.Kind = yaml.SequenceNode
		if v == '{' {
			node.Kind = yaml.MappingNode
		}
		// Both kinds list their content flat; a mapping alternates key and value.
		for dec.More() {
			child, err := yamlNode(dec)
			if err != nil {
				return nil, err
			}
			node.Content = append(node.Content, child)
		}
		_, err = dec.Token()
	}
	return node, err
}

func quoteYAMLString(s string) bool {
	// YAML 1.1 readers also recognize these booleans and special keys.
	switch strings.ToLower(s) {
	case "y", "yes", "n", "no", "on", "off", "<<", "=":
		return true
	}
	if ip, err := netip.ParseAddr(s); err == nil && ip.Is4() {
		return false
	}
	// A text block cannot hold these safely. Readers also disagree about
	// which strings are numbers, times or dates.
	return strings.ContainsAny(s, "\t\r\u0085\u2028\u2029") ||
		strings.HasPrefix(s, "\n") || strings.HasPrefix(s, " ") ||
		strings.Trim(s, "0123456789.:+-_eETtZz ") == ""
}

// Result reports the outcome of a command that returns data. Table mode writes
// the human-readable message; json/yaml mode encodes data instead, so -o json
// stays machine-parseable on commands that report a resource rather than
// rendering a table.
//
// Usage: `return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd),
// resp, "Server created (ID: %d)\n", resp.Id)`.
func Result(out io.Writer, format Format, data any, msg string, args ...any) error {
	return Print(out, format, data, func(w io.Writer) {
		fmt.Fprintf(w, msg, args...)
	})
}

func NewTabWriter(out io.Writer) *tabwriter.Writer {
	return tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
}

func PrintRow(w *tabwriter.Writer, fields ...any) {
	strs := make([]string, len(fields))
	for i, f := range fields {
		strs[i] = fmt.Sprintf("%v", f)
	}
	fmt.Fprintln(w, strings.Join(strs, "\t"))
}

// Pstr safely dereferences a pointer for display. Returns "<none>" for nil.
func Pstr[T any](p *T) string {
	if p == nil {
		return "<none>"
	}
	return fmt.Sprintf("%v", *p)
}
