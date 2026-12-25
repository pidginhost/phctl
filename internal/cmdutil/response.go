package cmdutil

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	pidginhost "github.com/pidginhost/sdk-go"
)

// DecodeSDKBody reads the complete response when the SDK expects a different
// success model. A failed read can leave a partial body in the SDK's buffer.
// Only a model decode error is recoverable, and only at the expected status.
func DecodeSDKBody(resp *http.Response, err error, status int, dst any) bool {
	if resp == nil || resp.StatusCode != status || resp.Body == nil {
		return false
	}
	var apiErr *pidginhost.GenericOpenAPIError
	if err != nil && !errors.As(err, &apiErr) {
		return false
	}
	data, readErr := io.ReadAll(resp.Body)
	return readErr == nil && json.Unmarshal(data, dst) == nil
}

// MatchesDNSName checks the labels echoed by registration and email. The API
// converts non-ASCII labels to IDNA, so only compare ASCII labels directly.
func MatchesDNSName(requested, returned string) bool {
	want := strings.Split(strings.Trim(strings.TrimSpace(requested), "."), ".")
	got := strings.Split(returned, ".")
	if len(want) != len(got) {
		return false
	}
	for i, label := range want {
		if strings.TrimSpace(got[i]) == "" {
			return false
		}
		if strings.IndexFunc(label, func(r rune) bool { return r > 127 }) == -1 && !strings.EqualFold(label, got[i]) {
			return false
		}
	}
	return true
}
