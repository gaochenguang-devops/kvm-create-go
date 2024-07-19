windows
go env -w CGO_ENABLED=0 GOOS=windows GOARCH=amd64
 go build -o kvmcreate.exe -ldflags "-X vm/version.buildDate=$(date -u +'%Y-%m-%dT%H:%M:%SZ')" .\main.go

linux
go env -w CGO_ENABLED=0 GOOS=linux GOARCH=amd64
go build -o kvmcreate -ldflags "-X vm/version.buildDate=$(date -u +'%Y-%m-%dT%H:%M:%SZ') -X vm/version.version=V1.1" .\main.go
go env -w CGO_ENABLED=0 GOOS=windows GOARCH=amd64