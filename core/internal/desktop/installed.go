package desktop

import "github.com/armanlife/arman-vpn-client/core/internal/service"

// installedPrograms lists the applications installed on this computer, for
// the TUN settings' choice of programs that skip the VPN (GET
// /api/tun/installed). It is nil where the platform has none to list (only
// Windows lists them, from the Start menu, the installed-apps registry and
// App Paths).
var installedPrograms func() ([]service.InstalledProgram, error)
