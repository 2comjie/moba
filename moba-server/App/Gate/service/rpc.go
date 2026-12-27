package service

import (
	"context"
	"errors"

	"github.com/2comjie/moba-server/internal/errcode"
	"github.com/2comjie/moba-server/internal/packet"
	packetpb "github.com/2comjie/moba-server/pb/packet"
	gatepb "github.com/2comjie/moba-server/pb/rpc/gate"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Server) Push(_ context.Context, req *gatepb.PushReq) (*gatepb.PushRsp, error) {
	if req.Uid == 0 {
		return nil, status.Error(codes.InvalidArgument, "missing uid")
	}
	frame, err := packet.Encode(req.Packet)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	bizErr := s.sessions.Send(req.Uid, req.RouteToken, frame)
	switch {
	case bizErr == nil:
		return &gatepb.PushRsp{}, nil
	case errors.Is(bizErr, errcode.ErrSessionClosed):
		return nil, status.Error(codes.NotFound, "session not found on gate")
	case errors.Is(bizErr, errcode.ErrSendQueueFull):
		return nil, status.Error(codes.ResourceExhausted, "session send queue full")
	default:
		return nil, status.Error(codes.Internal, "gate push failed")
	}
}

func (s *Server) Broadcast(_ context.Context, msg *packetpb.Push) (*gatepb.BroadcastRsp, error) {
	frame, err := packet.Encode(msg)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	return &gatepb.BroadcastRsp{
		QueuedCount: s.sessions.Broadcast(frame),
	}, nil
}
