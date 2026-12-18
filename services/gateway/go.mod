module github.com/paciorek-lukasz/board-game-picker/services/gateway

go 1.26.0

require (
	github.com/golang-jwt/jwt/v5 v5.4.0
	github.com/kelseyhightower/envconfig v1.4.0
	github.com/paciorek-lukasz/board-game-picker/proto v0.0.0-00010101000000-000000000000
	github.com/sony/gobreaker/v2 v2.4.0
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260706201446-f0a921348800
	google.golang.org/grpc v1.84.0
	google.golang.org/protobuf v1.36.12
)

require (
	golang.org/x/net v0.57.0 // indirect
	golang.org/x/sys v0.47.0 // indirect
	golang.org/x/text v0.40.0 // indirect
	golang.org/x/time v0.16.0 // indirect
)

replace github.com/paciorek-lukasz/board-game-picker/proto => ../../proto
