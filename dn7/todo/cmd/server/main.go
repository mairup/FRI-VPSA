package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"sync"

	"todo/proto/todopb"
	"todo/storage"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

func main() {
	pPtr := flag.Int("p", 9876, "port number")
	flag.Parse()

	grpcServer := grpc.NewServer()
	crudServer := NewServerCRUD()
	todopb.RegisterCRUDServer(grpcServer, crudServer)

	hostName, err := os.Hostname()
	if err != nil {
		panic(err)
	}
	url := fmt.Sprintf(":%v", *pPtr)
	listener, err := net.Listen("tcp", url)
	if err != nil {
		panic(err)
	}
	fmt.Printf("gRPC server listening at %v%v\n", hostName, url)
	if err := grpcServer.Serve(listener); err != nil {
		panic(err)
	}
}

type serverCRUD struct {
	todopb.UnimplementedCRUDServer
	todoStore *storage.TodoStorage
	subLock   sync.Mutex
	subs      map[grpc.ServerStreamingServer[todopb.TodoEvent]]struct{}
}

func NewServerCRUD() *serverCRUD {
	return &serverCRUD{
		todoStore: storage.NewTodoStorage(),
		subs:      make(map[grpc.ServerStreamingServer[todopb.TodoEvent]]struct{}),
	}
}

func toStatus(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, storage.ErrorNotFound):
		return status.Error(codes.NotFound, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

func (s *serverCRUD) Create(ctx context.Context, in *todopb.Todo) (*emptypb.Empty, error) {
	var ret struct{}
	err := s.todoStore.Create(&storage.Todo{Task: in.Task, Completed: in.Completed}, &ret)
	if err == nil {
		s.broadcast(in, "create")
	}
	return &emptypb.Empty{}, toStatus(err)
}

func (s *serverCRUD) Read(ctx context.Context, in *todopb.Todo) (*todopb.TodoStorage, error) {
	dict := make(map[string](storage.Todo))
	err := s.todoStore.Read(&storage.Todo{Task: in.Task, Completed: in.Completed}, &dict)
	pbDict := todopb.TodoStorage{}
	for k, v := range dict {
		pbDict.Todos = append(pbDict.Todos, &todopb.Todo{Task: k, Completed: v.Completed})
	}
	return &pbDict, toStatus(err)
}

func (s *serverCRUD) Update(ctx context.Context, in *todopb.Todo) (*emptypb.Empty, error) {
	var ret struct{}
	err := s.todoStore.Update(&storage.Todo{Task: in.Task, Completed: in.Completed}, &ret)
	if err == nil {
		s.broadcast(in, "update")
	}
	return &emptypb.Empty{}, toStatus(err)
}

func (s *serverCRUD) Delete(ctx context.Context, in *todopb.Todo) (*emptypb.Empty, error) {
	var ret struct{}
	err := s.todoStore.Delete(&storage.Todo{Task: in.Task, Completed: in.Completed}, &ret)
	if err == nil {
		s.broadcast(in, "delete")
	}
	return &emptypb.Empty{}, toStatus(err)
}

func (s *serverCRUD) Subscribe(e *emptypb.Empty, stream grpc.ServerStreamingServer[todopb.TodoEvent]) error {
	s.subLock.Lock()
	s.subs[stream] = struct{}{}
	s.subLock.Unlock()

	<-stream.Context().Done()

	s.subLock.Lock()
	delete(s.subs, stream)
	s.subLock.Unlock()

	return status.FromContextError(stream.Context().Err()).Err()
}

func (s *serverCRUD) broadcast(todo *todopb.Todo, action string) {
	event := &todopb.TodoEvent{T: todo, Action: action}
	s.subLock.Lock()
	streams := make([]grpc.ServerStreamingServer[todopb.TodoEvent], 0, len(s.subs))
	for stream := range s.subs {
		streams = append(streams, stream)
	}
	s.subLock.Unlock()
	for _, stream := range streams {
		stream.Send(event)
	}
}
