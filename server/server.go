// The server answers SayHello and includes its pod name in every reply.
package main

import (
	"context"
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/xds"

	pb "github.com/Lieltavorxyz/grpc-mesh-app/proto"
)

type greeter struct {
	pb.UnimplementedGreeterServer
	pod string
}

func (g *greeter) SayHello(_ context.Context, req *pb.HelloRequest) (*pb.HelloReply, error) {
	return &pb.HelloReply{Message: "Hello " + req.Name, Pod: g.pod}, nil
}

// grpcServer is what we need from both grpc.Server and xds.GRPCServer.
type grpcServer interface {
	grpc.ServiceRegistrar
	Serve(net.Listener) error
	GracefulStop()
	Stop()
}

// reportServingMode keeps the health status in step with xDS. An xDS server
// refuses calls until the control plane sends its configuration, so the pod
// must not be marked ready before then.
func reportServingMode(h *health.Server) xds.ServingModeCallbackFunc {
	return func(addr net.Addr, args xds.ServingModeChangeArgs) {
		log.Printf("xDS serving mode on %s: %s (error: %v)", addr, args.Mode, args.Err)
		if args.Mode == connectivity.ServingModeServing {
			h.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
		} else {
			h.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
		}
	}
}

func newServer(useXDS bool, h *health.Server) (grpcServer, error) {
	creds := grpc.Creds(insecure.NewCredentials())
	if !useXDS {
		return grpc.NewServer(creds), nil // healthy as soon as it starts
	}
	h.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
	return xds.NewGRPCServer(creds, xds.ServingModeCallback(reportServingMode(h)))
}

func main() {
	addr := flag.String("addr", ":50051", "address for SayHello")
	healthAddr := flag.String("health-addr", ":50052", "address for Kubernetes health checks")
	useXDS := flag.Bool("xds", true, "get configuration from the mesh; set to false to run locally")
	host, err := os.Hostname() // in Kubernetes this is the pod name
	if err != nil {
		log.Fatalf("read hostname: %v", err)
	}
	pod := flag.String("pod", host, "name to include in replies")
	flag.Parse()

	h := health.NewServer()
	srv, err := newServer(*useXDS, h)
	if err != nil {
		log.Fatalf("create server: %v", err)
	}
	pb.RegisterGreeterServer(srv, &greeter{pod: *pod})

	// Health checks use a plain server, so Kubernetes does not depend on the mesh.
	healthSrv := grpc.NewServer()
	healthpb.RegisterHealthServer(healthSrv, h)

	go serve(healthSrv, *healthAddr)
	go serve(srv, *addr)
	log.Printf("pod %s: SayHello on %s, health on %s, xDS %t", *pod, *addr, *healthAddr, *useXDS)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	log.Print("shutting down, finishing calls in progress")
	h.Shutdown()
	force := time.AfterFunc(10*time.Second, srv.Stop)
	defer force.Stop()
	srv.GracefulStop()
	healthSrv.Stop()
}

// listen uses IPv4 only. Google's mesh sends configuration for 0.0.0.0:<port>, and
// gRPC accepts it only if the server reports that same address.
func listen(addr string) (net.Listener, error) {
	return net.Listen("tcp4", addr)
}

func serve(s grpcServer, addr string) {
	lis, err := listen(addr)
	if err != nil {
		log.Fatalf("listen on %s: %v", addr, err)
	}
	if err := s.Serve(lis); err != nil {
		log.Fatalf("serve on %s: %v", addr, err)
	}
}
