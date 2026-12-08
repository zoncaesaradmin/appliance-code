module appliance-code/services/controlplane

go 1.26.0

require (
	appliance-code/sdk/golang/testdb v0.0.0
	appliance-code/sdk/golang/geosnapshot v0.0.0-00010101000000-000000000000
	appliance-code/sdk/golang/servicehealth v0.0.0-00010101000000-000000000000
	github.com/google/uuid v1.6.0
	github.com/jackc/pgx/v5 v5.7.6
	github.com/klauspost/compress v1.18.0
	github.com/zoncaesaradmin/platformkit v0.1.0
	golang.org/x/crypto v0.53.0
	gopkg.in/yaml.v3 v3.0.1
	modernc.org/sqlite v1.50.1
)

replace appliance-code/sdk/golang/servicehealth => ../../sdk/golang/servicehealth

replace appliance-code/sdk/golang/testdb => ../../sdk/golang/testdb

replace appliance-code/sdk/golang/geosnapshot => ../../sdk/golang/geosnapshot

require (
	github.com/dustin/go-humanize v1.0.1 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	github.com/kr/text v0.2.0 // indirect
	github.com/mattn/go-colorable v0.1.13 // indirect
	github.com/mattn/go-isatty v0.0.20 // indirect
	github.com/ncruces/go-strftime v1.0.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/rogpeppe/go-internal v1.16.0 // indirect
	github.com/rs/zerolog v1.34.0 // indirect
	golang.org/x/sync v0.21.0 // indirect
	golang.org/x/sys v0.46.0 // indirect
	golang.org/x/text v0.38.0 // indirect
	modernc.org/libc v1.72.3 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.11.0 // indirect
)
