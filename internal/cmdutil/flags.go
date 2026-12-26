package cmdutil

import "github.com/spf13/pflag"

// The Given* helpers return a flag's value only if it was passed, which is
// what a PATCH body needs: nil means "leave it alone".
func GivenString(flags *pflag.FlagSet, name string) *string {
	if !flags.Changed(name) {
		return nil
	}
	v, _ := flags.GetString(name)
	return &v
}

func GivenInt32(flags *pflag.FlagSet, name string) *int32 {
	if !flags.Changed(name) {
		return nil
	}
	v, _ := flags.GetInt32(name)
	return &v
}
