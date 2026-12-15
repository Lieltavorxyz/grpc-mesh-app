package main

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	pb "github.com/Lieltavorxyz/grpc-mesh-app/proto"
)

func TestTallyListsPodsInOrderWithFailures(t *testing.T) {
	got := (&tally{pods: map[string]int{"server-b": 1, "server-a": 2}, failed: 3}).String()
	if want := "server-a=2 server-b=1 failed=3"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Every third call fails.
type flakyServer struct {
	pb.UnimplementedGreeterServer
	calls atomic.Int32
}

func (s *flakyServer) SayHello(context.Context, *pb.HelloRequest) (*pb.HelloReply, error) {
	if s.calls.Add(1)%3 == 0 {
		return nil, status.Error(codes.Internal, "boom")
	}
	return &pb.HelloReply{Message: "hi", Pod: "server-a"}, nil
}

func TestCallLoopCountsRepliesAndKeepsGoingAfterFailures(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	pb.RegisterGreeterServer(srv, &flakyServer{})
	go srv.Serve(lis)
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	calls, last := 0, ""
	callLoop(ctx, pb.NewGreeterClient(conn), "test", time.Millisecond, func(s *tally) {
		calls++
		last = s.String()
		if calls == 6 {
			cancel()
		}
	})
	if want := "server-a=4 failed=2"; last != want {
		t.Errorf("after %d calls the tally is %q, want %q", calls, last, want)
	}
}
