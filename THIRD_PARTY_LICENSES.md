# Third-party licences

Go modules linked into the mesh-node binaries (which ones depends on the
target operating system):

| Module | Licence | Used for |
| --- | --- | --- |
| [tinygo.org/x/bluetooth](https://github.com/tinygo-org/bluetooth) | BSD-3-Clause | BLE on Linux, macOS and Windows |
| [github.com/tinygo-org/cbgo](https://github.com/tinygo-org/cbgo) | Apache-2.0 | CoreBluetooth bindings (macOS) |
| [github.com/godbus/dbus](https://github.com/godbus/dbus) | BSD-2-Clause | BlueZ over D-Bus (Linux) |
| [github.com/saltosystems/winrt-go](https://github.com/saltosystems/winrt-go) | MIT | WinRT Bluetooth (Windows) |
| [github.com/go-ole/go-ole](https://github.com/go-ole/go-ole) | MIT | COM/WinRT (Windows) |
| [fyne.io/systray](https://github.com/fyne-io/systray) | Apache-2.0 | Menu bar tray (macOS) |
| [github.com/sirupsen/logrus](https://github.com/sirupsen/logrus) | MIT | Logging inside the BLE library |
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) | BSD-3-Clause | System calls |
| Go standard library | BSD-3-Clause | |

The full licence texts ship with each module (`go mod download`, then see the
module directory) and with the Go distribution.
