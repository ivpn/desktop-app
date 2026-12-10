module github.com/ivpn/desktop-app/cli

go 1.26.0

toolchain go1.26.12

require (
	github.com/ivpn/desktop-app/daemon v0.0.0
	github.com/ivpn/desktop-app/daemon/protocol/ivpnclient v0.0.0
	golang.org/x/crypto v0.61.0
	golang.org/x/sys v0.51.0
	golang.org/x/term v0.49.0
)

require (
	github.com/davecgh/go-spew v1.1.1 // indirect
	github.com/fsnotify/fsnotify v1.9.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/pmezard/go-difflib v1.0.0 // indirect
	github.com/stretchr/testify v1.11.1 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.zx2c4.com/wireguard/windows v0.5.3 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

replace github.com/ivpn/desktop-app/daemon => ../daemon

replace github.com/ivpn/desktop-app/daemon/protocol/ivpnclient => ../daemon/protocol/ivpnclient
