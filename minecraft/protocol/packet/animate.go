package packet

import (
	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

const (
	AnimateActionSwingArm = iota + 1
	_
	AnimateActionStopSleep
	AnimateActionCriticalHit
	AnimateActionMagicCriticalHit
)

const (
	AnimateSwingSourceNone = iota + 1
	AnimateSwingSourceBuild
	AnimateSwingSourceMine
	AnimateSwingSourceInteract
	AnimateSwingSourceAttack
	AnimateSwingSourceUseItem
	AnimateSwingSourceThrowItem
	AnimateSwingSourceDropItem
	AnimateSwingSourceEvent

	// animateSwingSourceEnd follows the last swing source. Add new ones above it.
	animateSwingSourceEnd
)

var swingSources = protocol.NewStringEnum[uint8]("swing source", 1, animateSwingSourceEnd, []string{
	AnimateSwingSourceNone:      "none",
	AnimateSwingSourceBuild:     "build",
	AnimateSwingSourceMine:      "mine",
	AnimateSwingSourceInteract:  "interact",
	AnimateSwingSourceAttack:    "attack",
	AnimateSwingSourceUseItem:   "useitem",
	AnimateSwingSourceThrowItem: "throwitem",
	AnimateSwingSourceDropItem:  "dropitem",
	AnimateSwingSourceEvent:     "event",
})

// Animate is sent by the server to send a player animation from one player to all viewers of that player. It
// is used for a couple of actions, such as arm swimming and critical hits.
type Animate struct {
	// ActionType is the ID of the animation action to execute. It is one of the action type constants that
	// may be found above.
	ActionType uint8
	// EntityRuntimeID is the runtime ID of the player that the animation should be played upon. The runtime
	// ID is unique for each world session, and entities are generally identified in packets using this
	// runtime ID.
	EntityRuntimeID uint64
	// Data ...
	Data float32
	// SwingSource is the source for swing actions. It is one of the action type constants that
	// may be found above.
	SwingSource uint8
	// Hand is the hand that is animating, used for swing actions. It is one of the protocol.HandSlot
	// constants.
	Hand uint8
}

// ID ...
func (*Animate) ID() uint32 {
	return IDAnimate
}

func (pk *Animate) Marshal(io protocol.IO) {
	io.Uint8(&pk.ActionType)
	io.ActorRuntimeID(&pk.EntityRuntimeID)
	io.Float32(&pk.Data)
	hasSwingSource := pk.SwingSource != 0
	io.Bool(&hasSwingSource)
	if hasSwingSource {
		swingSources.Marshal(io, &pk.SwingSource)
	} else if pk.SwingSource != 0 {
		pk.SwingSource = 0
	}
	io.Uint8(&pk.Hand)
}
