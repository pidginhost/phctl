package config

import (
	"strings"
	"testing"
)

func TestPromptLabel(t *testing.T) {
	tests := []struct {
		name, content, envToken, envName, want string
	}{
		{name: "one connection", content: oneConnection},
		{name: "one connection, env token", content: oneConnection, envToken: "env-token"},
		{name: "several", content: severalConnections, want: "[client-x: x@example.com] "},
		{name: "account unknown", content: severalConnections, envName: "client-y", want: "[client-y] "},
		{name: "several, env token", content: severalConnections, envToken: "env-token", want: "[PIDGINHOST_API_TOKEN] "},
		{name: "unknown context", content: strings.Replace(severalConnections, "current_context: client-x", "current_context: nope", 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t, tt.content)
			t.Setenv("PIDGINHOST_API_TOKEN", tt.envToken)
			t.Setenv("PHCTL_CONTEXT", tt.envName)
			if got := PromptLabel(); got != tt.want {
				t.Errorf("PromptLabel() = %q, want %q", got, tt.want)
			}
		})
	}
}
