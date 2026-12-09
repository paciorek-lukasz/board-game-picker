// Package rpc is the gRPC transport of the recommendgame service.
package rpc

import (
	pb "github.com/paciorek-lukasz/board-game-picker/proto/recommendgame"
)

// Server implements the RecommendGameService. The RPCs answer Unimplemented until they are
// written one by one, so that the service already starts, reports its health and logs calls.
type Server struct {
	pb.UnimplementedRecommendGameServiceServer
}

func NewGrpcServer() *Server { return &Server{} }
