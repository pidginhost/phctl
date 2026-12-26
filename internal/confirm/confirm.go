package confirm

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// Label returns the text shown before a prompt that touches an account. The
// root command sets it; it is empty for people with one account.
var Label = func() string { return "" }

// Action asks before doing something in the selected account.
func Action(in io.Reader, out io.Writer, msg string) bool {
	return Local(in, out, Label()+msg)
}

// Local asks before doing something on this machine only.
func Local(in io.Reader, out io.Writer, msg string) bool {
	fmt.Fprintf(out, "%s [y/N]: ", msg)
	reader := bufio.NewReader(in)
	answer, _ := reader.ReadString('\n')
	answer = strings.TrimSpace(strings.ToLower(answer))
	return answer == "y" || answer == "yes"
}
