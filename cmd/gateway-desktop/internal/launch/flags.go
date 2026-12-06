package launch

import (
	"flag"

	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
)

func ParseDesktopFlags(rawArgs []string) (addr string, addrCustom bool, dataFlag string, err error) {
	fs := flag.NewFlagSet("gateway-desktop", flag.ContinueOnError)
	addrPtr := fs.String("addr", buildinfo.DefaultAddr(), "HTTP listening address")
	dataPtr := fs.String("data", "", "Local registry and settings directory (defaults to user config dir)")
	if err := fs.Parse(filterLaunchArgs(rawArgs)); err != nil {
		return "", false, "", err
	}
	custom := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "addr" {
			custom = true
		}
	})
	return *addrPtr, custom, *dataPtr, nil
}
