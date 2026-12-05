package main

import (
	"context"
	"flag"
	"fmt"
	"sync"
	"time"

	"todo/proto/todopb"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

func main() {
	sPtr := flag.String("s", "localhost", "server name")
	pPtr := flag.Int("p", 9876, "port number")
	flag.Parse()

	url := fmt.Sprintf("%v:%v", *sPtr, *pPtr)
	fmt.Printf("gRPC client connecting to %v\n", url)
	conn, err := grpc.NewClient(url, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		panic(err)
	}
	defer conn.Close()

	grpcClient := todopb.NewCRUDClient(conn)

	subCtx, cancelSub := context.WithCancel(context.Background())
	stream, err := grpcClient.Subscribe(subCtx, &emptypb.Empty{})
	if err != nil {
		panic(err)
	}

	time.Sleep(500 * time.Millisecond)

	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			event, err := stream.Recv()
			if err != nil {
				if status.Code(err) == codes.Canceled {
					fmt.Println("subscribe: preklicano")
				} else {
					fmt.Println("subscribe: napaka:", err)
				}
				return
			}
			fmt.Printf("dogodek: %s %v\n", event.Action, event.T)
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		runActions(grpcClient)
		cancelSub()
	}()

	wg.Wait()
}

func callCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), time.Second)
}

func runActions(grpcClient todopb.CRUDClient) {
	lecturesCreate := todopb.Todo{Task: "predavanja", Completed: false}
	lecturesUpdate := todopb.Todo{Task: "predavanja", Completed: true}
	practicals := todopb.Todo{Task: "vaje", Completed: false}

	fmt.Print("1. Create: ")
	ctx, cancel := callCtx()
	if _, err := grpcClient.Create(ctx, &lecturesCreate); err != nil {
		cancel()
		panic(err)
	}
	cancel()
	fmt.Println("done")
	time.Sleep(time.Second)

	fmt.Print("2. Update: ")
	ctx, cancel = callCtx()
	if _, err := grpcClient.Update(ctx, &lecturesUpdate); err != nil {
		cancel()
		panic(err)
	}
	cancel()
	fmt.Println("done")
	time.Sleep(time.Second)

	fmt.Print("3. Create: ")
	ctx, cancel = callCtx()
	if _, err := grpcClient.Create(ctx, &practicals); err != nil {
		cancel()
		panic(err)
	}
	cancel()
	fmt.Println("done")
	time.Sleep(time.Second)

	fmt.Print("4. Delete: ")
	ctx, cancel = callCtx()
	if _, err := grpcClient.Delete(ctx, &practicals); err != nil {
		cancel()
		panic(err)
	}
	cancel()
	fmt.Println("done")
	time.Sleep(time.Second)

	fmt.Print("5. Delete (neobstoječ zapis): ")
	ctx, cancel = callCtx()
	_, err := grpcClient.Delete(ctx, &practicals)
	cancel()
	fmt.Println("koda napake:", status.Code(err))
	time.Sleep(time.Second)
}
