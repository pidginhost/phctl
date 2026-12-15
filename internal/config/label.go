package config

import "fmt"

// PromptLabel names the account a confirmation applies to. It is empty with a
// single saved connection, and when the selection is invalid: the command then
// fails before it reaches the API.
func PromptLabel() string {
	src, err := Current()
	switch {
	case err != nil || !src.Several:
		return ""
	case src.Context == "":
		return "[PIDGINHOST_API_TOKEN] "
	case src.Account == "":
		return fmt.Sprintf("[%s] ", src.Context)
	default:
		return fmt.Sprintf("[%s: %s] ", src.Context, src.Account)
	}
}
