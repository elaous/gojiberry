module github.com/elaous/gojiberry/examples/canvas-app

go 1.26.11

toolchain go1.26.12

require (
	encore.dev v1.57.5
	github.com/elaous/gojiberry v0.0.0
	github.com/elaous/xango v0.1.1
	github.com/google/uuid v1.6.0
	github.com/jackc/pgx/v5 v5.10.0
)

require (
	github.com/fsnotify/fsnotify v1.10.1 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/elaous/gojiberry => ../..
