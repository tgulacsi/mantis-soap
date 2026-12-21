module github.com/tgulacsi/mantis-soap

require (
	github.com/UNO-SOFT/cli v0.0.0-20261009074406-95b18dbd4953
	github.com/UNO-SOFT/zlog v0.8.6
	github.com/dlclark/regexp2 v1.12.0
	github.com/tgulacsi/go v0.30.4
	github.com/titanous/json5 v1.0.0
	github.com/zRedShift/mimemagic v1.2.0
	golang.org/x/net v0.63.0
	golang.org/x/term v0.48.0
)

require (
	github.com/dgryski/go-linebreak v0.0.0-20180812204043-d8f37254e7d3 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/google/renameio/v2 v2.0.2 // indirect
	github.com/hooklift/gowsdl v0.5.0 // indirect
	github.com/valyala/bytebufferpool v1.0.0 // indirect
	github.com/valyala/quicktemplate v1.8.0 // indirect
	golang.org/x/exp v0.0.0-20261204235906-32bfc6760be1 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

go 1.27.0

// replace github.com/tgulacsi/go => ../go

replace github.com/peterbourgon/ff/v4 v4.0.0-beta.1 => github.com/UNO-SOFT/ff/v4 v4.0.0-beta.1.us

tool github.com/hooklift/gowsdl/cmd/gowsdl
