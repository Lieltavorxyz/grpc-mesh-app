# grpc-mesh-app

A Go gRPC client and server that use Cloud Service Mesh without sidecar proxies.

- `server/server.go` implements `SayHello` on port 50051. Each reply includes the pod name.
  Health checks use port 50052.
- `client/client.go` calls `SayHello` in a loop and counts replies per pod.
- `proto/helloworld.proto` is the contract between them.

The infrastructure and Kubernetes manifests are in the `grpc-infra` repository.

## How it uses the mesh

- The client dials an `xds:///` address, so the gRPC library gets the list of pods from the
  mesh and picks one for each call.
- The server is created with `xds.NewGRPCServer`. It reports itself ready only after the mesh
  has sent its configuration.

Both find the mesh through a bootstrap file that Google adds to the pod.

## Run it locally, without a mesh

```sh
go run ./server -xds=false
go run ./client -target localhost:50051   # in a second terminal
```

## Develop

```sh
make test     # vet and tests
make proto    # regenerate code after changing the .proto file
make images REGISTRY=<registry> TAG=v1.0.0   # build and push both images
```
