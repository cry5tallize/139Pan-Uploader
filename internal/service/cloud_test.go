package service

import (
	"crypto/tls"
	"net/http"
	"testing"
)

func TestStrictRestyClientVerifiesTLS(t *testing.T) {
	t.Parallel()
	client := strictRestyClient()
	transport, ok := client.GetClient().Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport type = %T", client.GetClient().Transport)
	}
	if transport.TLSClientConfig == nil || transport.TLSClientConfig.InsecureSkipVerify {
		t.Fatalf("TLS verification is not strict: %#v", transport.TLSClientConfig)
	}
	if transport.TLSClientConfig.MinVersion != tls.VersionTLS12 {
		t.Fatalf("TLS minimum = %d", transport.TLSClientConfig.MinVersion)
	}
}
