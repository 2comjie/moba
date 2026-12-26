package pb_binder

import (
	_ "github.com/2comjie/moba-server/pb/client" // 注册客户端协议描述符
	"github.com/2comjie/ntool/logx"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

type RequestBinding struct {
	Req protoreflect.MessageType
	Rsp protoreflect.MessageType
}

var requestBindings = make(map[uint32]RequestBinding)
var pushBindings = make(map[uint32]protoreflect.MessageType)
var routerIds = make(map[protoreflect.FullName]uint32)

func init() {
	protoregistry.GlobalFiles.RangeFiles(func(file protoreflect.FileDescriptor) bool {
		routes := file.Enums().ByName("RouterId")
		if routes == nil {
			return true
		}
		values := routes.Values()
		for i := 0; i < values.Len(); i++ {
			value := values.Get(i)
			if value.Number() == 0 {
				continue
			}
			routerId := uint32(value.Number())
			name := string(value.Name())
			req, _ := protoregistry.GlobalTypes.FindMessageByName(file.Package().Append(protoreflect.Name(name + "Req")))
			rsp, _ := protoregistry.GlobalTypes.FindMessageByName(file.Package().Append(protoreflect.Name(name + "Rsp")))
			push, _ := protoregistry.GlobalTypes.FindMessageByName(file.Package().Append(protoreflect.Name(name + "Push")))
			if req == nil && rsp == nil && push == nil {
				logx.Fatalf("pb_binder: 路由 %s 缺少对应消息", value.FullName())
			}
			if req != nil || rsp != nil {
				if req == nil || rsp == nil {
					logx.Fatalf("pb_binder: 路由 %s 必须同时定义 Req 和 Rsp", value.FullName())
				}
				if _, exists := requestBindings[routerId]; exists {
					logx.Fatalf("pb_binder: 请求路由编号重复 %d", routerId)
				}
				requestBindings[routerId] = RequestBinding{Req: req, Rsp: rsp}
				routerIds[req.Descriptor().FullName()] = routerId
				routerIds[rsp.Descriptor().FullName()] = routerId
			}
			if push != nil {
				if _, exists := pushBindings[routerId]; exists {
					logx.Fatalf("pb_binder: Push 路由编号重复 %d", routerId)
				}
				pushBindings[routerId] = push
				routerIds[push.Descriptor().FullName()] = routerId
			}
		}
		return true
	})
}

func Request(routerId uint32) (RequestBinding, bool) {
	binding, found := requestBindings[routerId]
	return binding, found
}

func Push(routerId uint32) (protoreflect.MessageType, bool) {
	messageType, found := pushBindings[routerId]
	return messageType, found
}

func RouterId(message proto.Message) (uint32, bool) {
	routerId, found := routerIds[message.ProtoReflect().Descriptor().FullName()]
	return routerId, found
}
