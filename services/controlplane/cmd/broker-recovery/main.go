package main

import (
	"context"
	"flag"
	"log"
	"os/signal"
	"syscall"

	"appliance-code/services/controlplane/internal/brokerrecovery"
)

func main() {
	namespace := flag.String("namespace", "", "broker namespace")
	broker := flag.String("broker", "", "broker StatefulSet name")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if err := brokerrecovery.Run(ctx, *namespace, *broker); err != nil {
		log.Fatal(err)
	}
}
