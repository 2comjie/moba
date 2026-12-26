package packet

import (
	"encoding/binary"
	"errors"
	"fmt"

	packetpb "github.com/2comjie/moba-server/pb/packet"
	"github.com/2comjie/nnet"
	"github.com/2comjie/ntool/errorx"
	"google.golang.org/protobuf/proto"
)

const (
	lenFieldBytes  = 4
	typeFieldBytes = 1
	frameHeadBytes = 5
	maxPkBytes     = 2 * 1024 * 1024
)

type withHeader interface {
	GetHeader() *packetpb.Header
}

func Encode(msg proto.Message) ([]byte, error) {
	var pkType byte
	switch msg.(type) {
	case *packetpb.Req:
		pkType = byte(packetpb.PkType_PkTypeReq)
	case *packetpb.Rsp:
		pkType = byte(packetpb.PkType_PkTypeRsp)
	case *packetpb.Push:
		pkType = byte(packetpb.PkType_PkTypePush)
	case *packetpb.Ping:
		pkType = byte(packetpb.PkType_PkTypePing)
	case *packetpb.Pong:
		pkType = byte(packetpb.PkType_PkTypePong)
	default:
		return nil, fmt.Errorf("packet: unsupported message type %T", msg)
	}

	if env, hasHeader := msg.(withHeader); hasHeader {
		if env.GetHeader() == nil || env.GetHeader().GetRouterId() == 0 {
			return nil, errors.New("packet: missing header or router_id")
		}
	}

	payloadBytes := typeFieldBytes + proto.Size(msg)
	if payloadBytes > maxPkBytes {
		return nil, fmt.Errorf("packet: size %d exceeds limit %d", payloadBytes, maxPkBytes)
	}

	frame := make([]byte, frameHeadBytes, lenFieldBytes+payloadBytes)
	frame[lenFieldBytes] = pkType

	frame, err := proto.MarshalOptions{}.MarshalAppend(frame, msg)
	if err != nil {
		return nil, err
	}

	binary.BigEndian.PutUint32(frame[:lenFieldBytes], uint32(len(frame)-lenFieldBytes))
	return frame, nil
}

func Decode(reader nnet.Reader) (proto.Message, error) {
	// Next 返回 LinkBuffer 零拷贝切片 必须在 Unmarshal 拷贝完毕后再回收
	defer reader.Release()

	prefix, err := reader.Next(lenFieldBytes)
	if err != nil {
		return nil, err
	}

	payloadBytes := binary.BigEndian.Uint32(prefix)
	if payloadBytes < typeFieldBytes || payloadBytes > uint32(maxPkBytes) {
		return nil, fmt.Errorf("packet: invalid length %d", payloadBytes)
	}

	payload, err := reader.Next(int(payloadBytes))
	if err != nil {
		return nil, err
	}

	var msg proto.Message
	switch packetpb.PkType(payload[0]) {
	case packetpb.PkType_PkTypeReq:
		msg = new(packetpb.Req)
	case packetpb.PkType_PkTypeRsp:
		msg = new(packetpb.Rsp)
	case packetpb.PkType_PkTypePush:
		msg = new(packetpb.Push)
	case packetpb.PkType_PkTypePing:
		msg = new(packetpb.Ping)
	case packetpb.PkType_PkTypePong:
		msg = new(packetpb.Pong)
	default:
		return nil, fmt.Errorf("packet: unknown packet type %d", payload[0])
	}

	if err := proto.Unmarshal(payload[typeFieldBytes:], msg); err != nil {
		return nil, err
	}

	if env, hasHeader := msg.(withHeader); hasHeader {
		if env.GetHeader() == nil || env.GetHeader().GetRouterId() == 0 {
			return nil, errors.New("packet: missing header or router_id")
		}
	}

	return msg, nil
}

func NewRsp(reqHeader *packetpb.Header, body proto.Message, bizErr errorx.IErr) (*packetpb.Rsp, error) {
	header := &packetpb.Header{
		Seq:      reqHeader.Seq,
		RouterId: reqHeader.RouterId,
	}
	if bizErr != nil {
		return &packetpb.Rsp{
			Header: header,
			Code:   bizErr.Code(),
			Msg:    bizErr.Msg(),
		}, nil
	}

	var raw []byte
	if body != nil {
		var err error
		raw, err = proto.Marshal(body)
		if err != nil {
			return nil, err
		}
	}
	return &packetpb.Rsp{
		Header: header,
		Body:   raw,
	}, nil
}

func NewPush(routerId uint32, body proto.Message) (*packetpb.Push, error) {
	var raw []byte
	if body != nil {
		var err error
		raw, err = proto.Marshal(body)
		if err != nil {
			return nil, err
		}
	}
	return &packetpb.Push{
		Header: &packetpb.Header{
			RouterId: routerId,
		},
		Body: raw,
	}, nil
}
