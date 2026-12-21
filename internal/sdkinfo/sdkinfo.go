// Package sdkinfo identifies the Braintrust Go SDK from Go build metadata.
package sdkinfo

import "runtime/debug"

// UserAgentHeader is the Braintrust SDK identification header.
const UserAgentHeader = "X-BT-User-Agent"

const modulePath = "github.com/braintrustdata/braintrust-sdk-go"

var version = func() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return buildVersion(info)
}()

// Version returns the SDK module version, or an empty string for a local build.
func Version() string {
	return version
}

// UserAgent returns the SDK product token. Builds without a module version
// identify themselves as devel.
func UserAgent() string {
	if version == "" {
		return "braintrust-sdk-go/devel"
	}
	return "braintrust-sdk-go/" + version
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
