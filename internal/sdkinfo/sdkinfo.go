// Package sdkinfo identifies the Braintrust Go SDK from Go build metadata.
package sdkinfo

import (
	"cmp"
	"runtime/debug"
)

// UserAgentHeader is X-BT-User-Agent in net/http's canonical form.
const UserAgentHeader = "X-Bt-User-Agent"

const (
	sdkName    = "braintrust-sdk-go"
	modulePath = "github.com/braintrustdata/" + sdkName
)

var version = func() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return buildVersion(info)
}()

var userAgent = userAgentForVersion(version)

// Version returns the SDK module version, or an empty string for a local build.
func Version() string {
	return version
}

// UserAgent returns the SDK product token, with devel for unversioned builds.
func UserAgent() string {
	return userAgent
}

func userAgentForVersion(version string) string {
	return sdkName + "/" + cmp.Or(version, "devel")
}

func buildVersion(info *debug.BuildInfo) string {
	if info.Main.Path == modulePath {
		return moduleVersion(&info.Main)
	}
	for _, dep := range info.Deps {
		if dep.Path == modulePath {
			return moduleVersion(dep)
		}
	}
	return ""
}

func moduleVersion(module *debug.Module) string {
	if module.Replace != nil {
		module = module.Replace
	}
	if module.Version == "(devel)" {
		return ""
	}
	return module.Version
}
