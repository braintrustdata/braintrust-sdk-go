package sdkinfo

import (
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUserAgentForVersion(t *testing.T) {
	require.Equal(t, "braintrust-sdk-go/devel", userAgentForVersion(""))
	require.Equal(t, "braintrust-sdk-go/v0.26.0", userAgentForVersion("v0.26.0"))
	require.Equal(t, "braintrust-sdk-go/v0.26.1-rc.1", userAgentForVersion("v0.26.1-rc.1"))
}

func TestBuildVersion(t *testing.T) {
	const release = "v0.26.0"
	for _, tt := range []struct {
		name string
		info debug.BuildInfo
		want string
	}{
		{
			name: "released dependency",
			info: debug.BuildInfo{
				Main: debug.Module{Path: "example.com/app", Version: "v1.2.3"},
				Deps: []*debug.Module{{Path: modulePath, Version: release}},
			},
			want: release,
		},
		{
			name: "released main module",
			info: debug.BuildInfo{Main: debug.Module{Path: modulePath, Version: release}},
			want: release,
		},
		{
			name: "local main module",
			info: debug.BuildInfo{Main: debug.Module{Path: modulePath, Version: "(devel)"}},
		},
		{
			name: "local replacement for a released dependency",
			info: debug.BuildInfo{Deps: []*debug.Module{{
				Path: modulePath, Version: release, Replace: &debug.Module{Path: "../sdk-go"},
			}}},
		},
		{
			name: "versioned replacement",
			info: debug.BuildInfo{Deps: []*debug.Module{{
				Path: modulePath, Version: release, Replace: &debug.Module{Path: "example.com/sdk-go", Version: "v0.26.1-rc.1"},
			}}},
			want: "v0.26.1-rc.1",
		},
		{
			name: "no version metadata",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, buildVersion(&tt.info))
		})
	}
}
