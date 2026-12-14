package externalx509svidissuer_test

import (
	"context"
	"testing"
	"time"

	"github.com/spiffe/spire-plugin-sdk/pluginsdk"
	"github.com/spiffe/spire-plugin-sdk/plugintest"
	issuerv1 "github.com/spiffe/spire-plugin-sdk/proto/spire/plugin/server/externalx509svidissuer/v1"
	configv1 "github.com/spiffe/spire-plugin-sdk/proto/spire/service/common/config/v1"
	"github.com/spiffe/spire-plugin-sdk/templates/server/externalx509svidissuer"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func Test(t *testing.T) {
	for _, tt := range []struct {
		name      string
		configure bool
		wantCode  codes.Code
	}{
		{name: "unconfigured", wantCode: codes.FailedPrecondition},
		{name: "configured", configure: true, wantCode: codes.Unimplemented},
	} {
		t.Run(tt.name, func(t *testing.T) {
			plugin := new(externalx509svidissuer.Plugin)
			client := new(issuerv1.ExternalX509SVIDIssuerPluginClient)
			configClient := new(configv1.ConfigServiceClient)
			plugintest.ServeInBackground(t, plugintest.Config{
				PluginServer:   issuerv1.ExternalX509SVIDIssuerPluginServer(plugin),
				PluginClient:   client,
				ServiceServers: []pluginsdk.ServiceServer{configv1.ConfigServiceServer(plugin)},
				ServiceClients: []pluginsdk.ServiceClient{configClient},
			})
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if tt.configure {
				_, err := configClient.Configure(ctx, &configv1.ConfigureRequest{
					CoreConfiguration: &configv1.CoreConfiguration{TrustDomain: "example.org"},
					HclConfiguration:  "{}",
				})
				require.NoError(t, err)
			}
			_, err := client.IssueX509SVID(ctx, &issuerv1.IssueX509SVIDRequest{})
			require.Equal(t, tt.wantCode, status.Code(err))
			stream, err := client.SubscribeAuthoritySnapshots(ctx, &issuerv1.SubscribeAuthoritySnapshotsRequest{})
			require.NoError(t, err)
			_, err = stream.Recv()
			require.Equal(t, tt.wantCode, status.Code(err))
		})
	}
}
