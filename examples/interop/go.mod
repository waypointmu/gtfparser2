// Example adapters for the interop seam. A module of its own: the engine never
// requires a Lua or JavaScript implementation.
module github.com/waypointmu/gtfparser2/v2/examples/interop

go 1.25.0

require (
	github.com/go-quickjs/go-quickjs v0.48.0
	github.com/waypointmu/gopher-lua v1.1.3-0.20261226203034-b374766d4462
	github.com/waypointmu/gtfparser2/v2 v2.0.0
)

require (
	github.com/go-quickjs/go-intl v0.11.0 // indirect
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/waypointmu/go-pcre v0.1.1 // indirect
	golang.org/x/sys v0.41.0 // indirect
)

replace (
	github.com/go-quickjs/go-quickjs => github.com/itsnotyoutoday/go-quickjs v0.0.0-20261215172623-78a207193993
	github.com/waypointmu/gtfparser2/v2 => ../..
)
