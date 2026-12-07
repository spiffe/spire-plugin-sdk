package externalx509svidissuerv1_test

import (
	"context"
	"testing"
	"time"

	"github.com/spiffe/spire-plugin-sdk/plugintest"
	issuerv1 "github.com/spiffe/spire-plugin-sdk/proto/spire/plugin/server/externalx509svidissuer/v1"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestIssueX509SVID(t *testing.T) {
	req := &issuerv1.IssueX509SVIDRequest{
		Csr: []byte("csr"),
		Profile: &issuerv1.X509SVIDProfile{
			SpiffeId:  "spiffe://example.org/workload",
			PublicKey: []byte("public-key"),
			Subject:   []byte{0x30, 0x00},
			DnsNames:  []string{"workload.example.org"},
			KeyUsages: []issuerv1.X509KeyUsage{issuerv1.X509KeyUsage_X509_KEY_USAGE_DIGITAL_SIGNATURE},
			ExtendedKeyUsages: []issuerv1.X509ExtendedKeyUsage{
				issuerv1.X509ExtendedKeyUsage_X509_EXTENDED_KEY_USAGE_SERVER_AUTH,
				issuerv1.X509ExtendedKeyUsage_X509_EXTENDED_KEY_USAGE_CLIENT_AUTH,
			},
			ExtraExtensions: []*issuerv1.X509Extension{{Oid: "1.2.3.4", Value: []byte{0x05, 0x00}, Critical: true}},
			NotBefore:       timestamppb.New(time.Unix(100, 0)),
			NotAfter:        timestamppb.New(time.Unix(200, 0)),
		},
		AuthorityVersion: "authority-1",
	}
	want := &issuerv1.IssueX509SVIDResponse{
		LeafCertificate:  []byte("leaf"),
		Intermediates:    [][]byte{[]byte("issuer"), []byte("intermediate")},
		AuthorityVersion: req.AuthorityVersion,
	}
	received := make(chan *issuerv1.IssueX509SVIDRequest, 1)
	client := serveIssuer(t, &fakeIssuer{
		issue: func(_ context.Context, req *issuerv1.IssueX509SVIDRequest) (*issuerv1.IssueX509SVIDResponse, error) {
			received <- req
			return want, nil
		},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	got, err := client.IssueX509SVID(ctx, req)
	require.NoError(t, err)
	require.True(t, proto.Equal(want, got))
	require.True(t, proto.Equal(req, <-received))
}

func TestSubscribeAuthoritySnapshots(t *testing.T) {
	snapshots := []*issuerv1.AuthoritySnapshot{
		{
			AuthorityVersion: "authority-1",
			AuthorityChains:  []*issuerv1.AuthorityChain{{Root: []byte("root-1"), Intermediates: [][]byte{[]byte("intermediate"), []byte("issuer")}}},
			PublishedAt:      timestamppb.New(time.Unix(100, 0)),
		},
		{
			AuthorityVersion: "authority-2",
			AuthorityChains:  []*issuerv1.AuthorityChain{{Root: []byte("root-2")}},
			PublishedAt:      timestamppb.New(time.Unix(200, 0)),
		},
	}
	stopped := make(chan struct{})
	client := serveIssuer(t, &fakeIssuer{
		subscribe: func(_ *issuerv1.SubscribeAuthoritySnapshotsRequest, stream issuerv1.ExternalX509SVIDIssuer_SubscribeAuthoritySnapshotsServer) error {
			defer close(stopped)
			for _, snapshot := range snapshots {
				if err := stream.Send(snapshot); err != nil {
					return err
				}
			}
			<-stream.Context().Done()
			return status.FromContextError(stream.Context().Err()).Err()
		},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stream, err := client.SubscribeAuthoritySnapshots(ctx, &issuerv1.SubscribeAuthoritySnapshotsRequest{})
	require.NoError(t, err)
	for _, want := range snapshots {
		got, err := stream.Recv()
		require.NoError(t, err)
		require.True(t, proto.Equal(want, got))
	}
	cancel()
	_, err = stream.Recv()
	require.Equal(t, codes.Canceled, status.Code(err))
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("plugin did not observe subscription cancellation")
	}
}

func TestPluginErrors(t *testing.T) {
	for _, tt := range []struct {
		name string
		code codes.Code
	}{
		{name: "invalid argument", code: codes.InvalidArgument},
		{name: "failed precondition", code: codes.FailedPrecondition},
		{name: "resource exhausted", code: codes.ResourceExhausted},
		{name: "unavailable", code: codes.Unavailable},
		{name: "internal", code: codes.Internal},
		{name: "unimplemented", code: codes.Unimplemented},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pluginErr := status.Error(tt.code, "provider failure")
			client := serveIssuer(t, &fakeIssuer{
				issue: func(context.Context, *issuerv1.IssueX509SVIDRequest) (*issuerv1.IssueX509SVIDResponse, error) {
					return nil, pluginErr
				},
				subscribe: func(*issuerv1.SubscribeAuthoritySnapshotsRequest, issuerv1.ExternalX509SVIDIssuer_SubscribeAuthoritySnapshotsServer) error {
					return pluginErr
				},
			})
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_, err := client.IssueX509SVID(ctx, &issuerv1.IssueX509SVIDRequest{})
			require.Equal(t, tt.code, status.Code(err))
			require.Equal(t, "provider failure", status.Convert(err).Message())
			stream, err := client.SubscribeAuthoritySnapshots(ctx, &issuerv1.SubscribeAuthoritySnapshotsRequest{})
			require.NoError(t, err)
			_, err = stream.Recv()
			require.Equal(t, tt.code, status.Code(err))
			require.Equal(t, "provider failure", status.Convert(err).Message())
		})
	}
}

type fakeIssuer struct {
	issuerv1.UnimplementedExternalX509SVIDIssuerServer
	issue     func(context.Context, *issuerv1.IssueX509SVIDRequest) (*issuerv1.IssueX509SVIDResponse, error)
	subscribe func(*issuerv1.SubscribeAuthoritySnapshotsRequest, issuerv1.ExternalX509SVIDIssuer_SubscribeAuthoritySnapshotsServer) error
}

func (p *fakeIssuer) IssueX509SVID(ctx context.Context, req *issuerv1.IssueX509SVIDRequest) (*issuerv1.IssueX509SVIDResponse, error) {
	return p.issue(ctx, req)
}

func (p *fakeIssuer) SubscribeAuthoritySnapshots(req *issuerv1.SubscribeAuthoritySnapshotsRequest, stream issuerv1.ExternalX509SVIDIssuer_SubscribeAuthoritySnapshotsServer) error {
	return p.subscribe(req, stream)
}

func serveIssuer(t *testing.T, plugin *fakeIssuer) *issuerv1.ExternalX509SVIDIssuerPluginClient {
	t.Helper()
	client := new(issuerv1.ExternalX509SVIDIssuerPluginClient)
	plugintest.ServeInBackground(t, plugintest.Config{
		PluginServer: issuerv1.ExternalX509SVIDIssuerPluginServer(plugin),
		PluginClient: client,
	})
	return client
}
