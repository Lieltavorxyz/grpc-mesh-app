package main

import (
	"context"
	"errors"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/xds"

	pb "github.com/Lieltavorxyz/grpc-mesh-app/proto"
)

func TestSayHelloReturnsGreetingAndPodName(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	pb.RegisterGreeterServer(srv, &greeter{pod: "server-abc"})
	go srv.Serve(lis)
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })

	reply, err := pb.NewGreeterClient(conn).SayHello(t.Context(), &pb.HelloRequest{Name: "mesh"})
	if err != nil {
		t.Fatalf("SayHello: %v", err)
	}
	if reply.Message != "Hello mesh" || reply.Pod != "server-abc" {
		t.Errorf("got message %q from pod %q, want \"Hello mesh\" from \"server-abc\"", reply.Message, reply.Pod)
	}
}

// The mesh sends configuration for 0.0.0.0:<port>. gRPC rejects it if the server
// reports the IPv6 form, [::]:<port>, and the server never becomes ready.
func TestListenReportsIPv4Address(t *testing.T) {
	lis, err := listen(":0")
	if err != nil {
		t.Fatal(err)
	}
	defer lis.Close()
	host, _, err := net.SplitHostPort(lis.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if host != "0.0.0.0" {
		t.Errorf("listening on %q, want 0.0.0.0", host)
	}
}

func TestHealthFollowsServingMode(t *testing.T) {
	h := health.NewServer()
	report := reportServingMode(h)
	addr := &net.TCPAddr{Port: 50051}

	steps := []struct {
		name string
		args xds.ServingModeChangeArgs
		want healthpb.HealthCheckResponse_ServingStatus
	}{
		{"waiting for xDS config", xds.ServingModeChangeArgs{Mode: connectivity.ServingModeNotServing, Err: errors.New("no listener")}, healthpb.HealthCheckResponse_NOT_SERVING},
		{"config received", xds.ServingModeChangeArgs{Mode: connectivity.ServingModeServing}, healthpb.HealthCheckResponse_SERVING},
		{"config removed", xds.ServingModeChangeArgs{Mode: connectivity.ServingModeNotServing}, healthpb.HealthCheckResponse_NOT_SERVING},
	}
	for _, s := range steps {
		report(addr, s.args)
		got, err := h.Check(context.Background(), &healthpb.HealthCheckRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != s.want {
			t.Errorf("%s: health is %v, want %v", s.name, got.Status, s.want)
		}
	}
}
