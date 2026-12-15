.PHONY: proto test images

proto:
	protoc --go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		proto/helloworld.proto

test:
	go vet ./...
	go test -race ./...

# Example: make images REGISTRY=us-central1-docker.pkg.dev/my-project/grpc-mesh TAG=v1.0.0
images:
	@test -n "$(REGISTRY)" || { echo "set REGISTRY"; exit 1; }
	@test -n "$(TAG)" && test "$(TAG)" != latest || { echo "set TAG to a version, not latest"; exit 1; }
	docker buildx build --platform linux/amd64 --target server -t $(REGISTRY)/server:$(TAG) --push .
	docker buildx build --platform linux/amd64 --target client -t $(REGISTRY)/client:$(TAG) --push .
