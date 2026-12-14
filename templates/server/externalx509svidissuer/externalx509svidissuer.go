package externalx509svidissuer

import (
	"context"
	"sync"

	"github.com/hashicorp/hcl"
	"github.com/spiffe/spire-plugin-sdk/pluginmain"
	issuerv1 "github.com/spiffe/spire-plugin-sdk/proto/spire/plugin/server/externalx509svidissuer/v1"
	configv1 "github.com/spiffe/spire-plugin-sdk/proto/spire/service/common/config/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Config defines provider-specific configuration.
// TODO: Add relevant configurables, or remove the config service if unnecessary.
type Config struct{}

// Plugin is a template for an external CA integration, not a certificate issuer.
type Plugin struct {
	issuerv1.UnimplementedExternalX509SVIDIssuerServer
	configv1.UnimplementedConfigServer

	configMtx sync.RWMutex
	config    *Config
}

func (p *Plugin) IssueX509SVID(ctx context.Context, req *issuerv1.IssueX509SVIDRequest) (*issuerv1.IssueX509SVIDResponse, error) {
	if _, err := p.getConfig(); err != nil {
		return nil, err
	}
	// TODO: Validate the CSR and profile, then request a certificate from the
	// provider using the exact authority version. Never fall back to local signing.
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

func (p *Plugin) SubscribeAuthoritySnapshots(req *issuerv1.SubscribeAuthoritySnapshotsRequest, stream issuerv1.ExternalX509SVIDIssuer_SubscribeAuthoritySnapshotsServer) error {
	if _, err := p.getConfig(); err != nil {
		return err
	}
	// TODO: Advertise all supported immutable authority versions and stream
	// updates until the caller cancels stream.Context().
	return status.Error(codes.Unimplemented, "not implemented")
}

func (p *Plugin) Configure(ctx context.Context, req *configv1.ConfigureRequest) (*configv1.ConfigureResponse, error) {
	config := new(Config)
	if err := hcl.Decode(config, req.HclConfiguration); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "failed to decode configuration: %v", err)
	}
	// TODO: Validate provider configuration before replacing the current config.
	p.configMtx.Lock()
	p.config = config
	p.configMtx.Unlock()
	return &configv1.ConfigureResponse{}, nil
}

func (p *Plugin) getConfig() (*Config, error) {
	p.configMtx.RLock()
	defer p.configMtx.RUnlock()
	if p.config == nil {
		return nil, status.Error(codes.FailedPrecondition, "not configured")
	}
	return p.config, nil
}

func main() {
	plugin := new(Plugin)
	pluginmain.Serve(
		issuerv1.ExternalX509SVIDIssuerPluginServer(plugin),
		configv1.ConfigServiceServer(plugin),
	)
}
