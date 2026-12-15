// The client calls SayHello in a loop and counts how many replies came from each pod.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"maps"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	_ "google.golang.org/grpc/xds" // adds support for xds:/// addresses

	pb "github.com/Lieltavorxyz/grpc-mesh-app/proto"
)

// tally counts replies per pod, and calls that failed.
type tally struct {
	pods   map[string]int
	failed int
}

func (t *tally) String() string {
	var b strings.Builder
	for _, pod := range slices.Sorted(maps.Keys(t.pods)) {
		fmt.Fprintf(&b, "%s=%d ", pod, t.pods[pod])
	}
	fmt.Fprintf(&b, "failed=%d", t.failed)
	return b.String()
}

// callLoop calls SayHello until ctx ends, and runs after once per call.
func callLoop(ctx context.Context, c pb.GreeterClient, name string, every time.Duration, after func(*tally)) {
	t := &tally{pods: map[string]int{}}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		reply, err := c.SayHello(callCtx, &pb.HelloRequest{Name: name})
		cancel()
		switch {
		case ctx.Err() != nil:
			return // shutting down, not a failed call
		case err != nil:
			t.failed++
			log.Printf("call failed: %v", err)
		default:
			t.pods[reply.Pod]++
			log.Printf("%q from %s", reply.Message, reply.Pod)
		}
		after(t)
	}
}

func main() {
	target := flag.String("target", "xds:///helloworld.helloworld.svc.cluster.local:50051", "server address; xds:/// uses the mesh")
	name := flag.String("name", "mesh", "name to send")
	every := flag.Duration("every", 500*time.Millisecond, "time between calls")
	flag.Parse()

	conn, err := grpc.NewClient(*target, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("create client for %s: %v", *target, err)
	}
	defer conn.Close()
	log.Printf("calling %s every %s", *target, *every)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	calls := 0
	callLoop(ctx, pb.NewGreeterClient(conn), *name, *every, func(t *tally) {
		if calls++; calls%10 == 0 {
			log.Printf("calls per pod: %s", t)
		}
	})
}
