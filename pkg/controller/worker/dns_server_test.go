package worker

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_splitDNSServer(t *testing.T) {
	tests := []struct {
		server   string
		wantAddr string
		wantPort *uint
		wantErr  bool
	}{
		{server: "10.0.0.53", wantAddr: "10.0.0.53"},
		{server: "10.0.0.53:5353", wantAddr: "10.0.0.53", wantPort: new(uint(5353))},
		{server: "2001:db8::53", wantAddr: "2001:db8::53"},
		{server: "[2001:db8::53]:5353", wantAddr: "2001:db8::53", wantPort: new(uint(5353))},
		{server: "10.0.0.53:dns", wantErr: true},
		{server: "10.0.0.53:70000", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.server, func(t *testing.T) {
			addr, port, err := splitDNSServer(tt.server)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantAddr, addr)
			require.Equal(t, tt.wantPort, port)
		})
	}
}
