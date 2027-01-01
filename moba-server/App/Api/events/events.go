package events

import "github.com/2comjie/moba-server/internal/event"

type Events struct {
	Login event.Topic[LoginEvent]
}

type LoginEvent struct {

}
