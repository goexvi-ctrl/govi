module govi

go 1.25.0

require (
	github.com/creack/pty v1.1.24
	github.com/pborman/getopt/v2 v2.0.0-20200816005738-fd0d075bf4de
	github.com/pborman/options v1.5.0
	golang.org/x/sys v0.46.0
	golang.org/x/text v0.39.0
)

require github.com/rivo/uniseg v0.4.7

require github.com/pborman/cfmt v1.0.0 // indirect

require github.com/goexvi-ctrl/smsh v0.2.1-0.20261231050340-b99ba3f24f9a

require (
	github.com/gdamore/encoding v1.0.1 // indirect
	github.com/gdamore/tcell/v2 v2.13.10
	github.com/lucasb-eyer/go-colorful v1.4.0 // indirect
	golang.org/x/term v0.44.0
)

replace github.com/gdamore/tcell/v2 => github.com/goexvi-ctrl/tcell/v2 v2.13.18
