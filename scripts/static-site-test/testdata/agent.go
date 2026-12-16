package sites

import (
	"net"
	"os"
	"testing"
	"time"

	agentv1 "github.com/pidginhost/ph-panel-agent/gen/proto/agent/v1"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

// Run in a private network namespace. A domain update from the panel
// stands in for the node control plane, not the archive or release RPCs.
func TestCLIWorker(t *testing.T) {
	id, host := os.Getenv("TEST_ACCOUNT"), os.Getenv("TEST_DOMAIN")
	require.NotEmpty(t, id)
	require.NotEmpty(t, host)
	n := newLiveNode(t)
	n.save(&agentv1.Tenant{Id: id, Username: "alice", Status: "active", Domains: []*agentv1.Domain{domain(host)}})
	listener, err := net.Listen("tcp", "127.0.0.1:19090")
	require.NoError(t, err)
	server := grpc.NewServer()
	agentv1.RegisterSiteServiceServer(server, n.svc)
	go func() { _ = server.Serve(listener) }()
	defer server.Stop()
	require.NoError(t, os.WriteFile("/tmp/node-ready", nil, 0600))
	require.Eventually(t, func() bool {
		b, err := os.ReadFile("/tmp/push")
		return err == nil && string(b) == host
	}, time.Minute, 50*time.Millisecond)
	n.serve(id, "alice", host)
	require.Eventually(t, func() bool {
		_, err := os.Stat("/tmp/done")
		return err == nil
	}, 2*time.Minute, 100*time.Millisecond)
}
