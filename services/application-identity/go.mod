module appliance-code/services/application-identity

go 1.26.0

require (
	appliance-code/sdk/golang/testdb v0.0.0
	appliance-code/sdk/golang/approval v0.0.0
	appliance-code/sdk/golang/servicehealth v0.0.0-00010101000000-000000000000
	appliance-code/sdk/golang/unitlocator v0.0.0
	github.com/jackc/pgx/v5 v5.13.0
)

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.3 // indirect
	golang.org/x/sync v0.22.0 // indirect
	golang.org/x/text v0.41.0 // indirect
)

replace appliance-code/sdk/golang/approval => ../../sdk/golang/approval

replace appliance-code/sdk/golang/servicehealth => ../../sdk/golang/servicehealth

replace appliance-code/sdk/golang/testdb => ../../sdk/golang/testdb

replace appliance-code/sdk/golang/unitlocator => ../../sdk/golang/unitlocator

replace appliance-code/sdk/golang/messaging => ../../sdk/golang/messaging

replace appliance-code/sdk/golang/gen/messaging => ../../sdk/golang/gen/messaging
