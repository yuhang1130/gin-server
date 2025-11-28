run:
	go run cmd/server/main.go

setup:
	go mod tidy
	go install github.com/cosmtrek/air@latest

reload:
	air -c .air.toml
