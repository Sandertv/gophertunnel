package minecraft

import (
	"bytes"
	_ "embed"
	"fmt"
	"sync"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// voxelShapes2259 is the VoxelShapes packet body BDS 1.26.70.3 (protocol 2259) sends before StartGame. With an
// empty packet the client cannot resolve the voxel shapes blocks refer to: their collision becomes empty.
//
//go:embed voxel_shapes_2259.bin
var voxelShapes2259 []byte

var vanillaVoxelShapes = sync.OnceValue(func() packet.VoxelShapes {
	var pk packet.VoxelShapes
	r := bytes.NewReader(voxelShapes2259)
	pk.Marshal(protocol.NewReader(r, 0, false))
	if r.Len() != 0 {
		panic(fmt.Sprintf("voxel_shapes_2259.bin: %d bytes left after decoding", r.Len()))
	}
	return pk
})

// voxelShapes returns the VoxelShapes packet sent before StartGame.
func voxelShapes() *packet.VoxelShapes {
	pk := vanillaVoxelShapes()
	return &pk
}
