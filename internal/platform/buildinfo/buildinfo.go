// Package buildinfo holds the version stamped into binaries at build time:
//
//	go build -ldflags "-X github.com/tyeca/arzthelfer/internal/platform/buildinfo.Version=v1.2.3 \
//	  -X github.com/tyeca/arzthelfer/internal/platform/buildinfo.Commit=abc123"
package buildinfo

var (
	Version = "dev"
	Commit  = "unknown"
)
