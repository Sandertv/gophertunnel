package packet

import (
	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

const (
	VirtualContainerCloseKindRequest = iota
	VirtualContainerCloseKindClosed
	VirtualContainerCloseKindConfirmed
)

const (
	VirtualContainerCloseCauseUnknown = iota
	VirtualContainerCloseCauseUserClosed
	VirtualContainerCloseCauseServerRequested
	VirtualContainerCloseCauseUserBusy
	VirtualContainerCloseCauseClientNotReady
	VirtualContainerCloseCauseInvalidContents
	VirtualContainerCloseCauseUICreationFailed
	VirtualContainerCloseCauseUICancelled
)

// VirtualContainerClose is sent by both the server and the client to close a virtual container screen.
type VirtualContainerClose struct {
	// SessionID is the ID of the virtual container session being closed, matching the SessionID sent in the
	// VirtualContainerOpen packet.
	SessionID uint64
	// Kind is the kind of close message. It is one of the VirtualContainerCloseKind constants above.
	Kind uint8
	// Cause is the reason the virtual container closed. It is one of the VirtualContainerCloseCause constants
	// above.
	Cause uint8
}

// ID ...
func (*VirtualContainerClose) ID() uint32 {
	return IDVirtualContainerClose
}

func (pk *VirtualContainerClose) Marshal(io protocol.IO) {
	io.Varuint64(&pk.SessionID)
	io.Uint8(&pk.Kind)
	io.Uint8(&pk.Cause)
}
