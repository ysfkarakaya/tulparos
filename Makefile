.PHONY: build-ui build test dev doctor map clean

build-ui:
	cd web && npm install && npm run build

build: build-ui
	go build -o bin/tulpar ./cmd/tulpar

test:
	go test -v ./...

dev:
	go run ./cmd/tulpar serve --dev --sandbox --port 9090

doctor:
	go run ./cmd/tulpar doctor

map:
	npx --yes repomix

clean:
	rm -rf bin .dev-data web/dist
