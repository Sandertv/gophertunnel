package protocol

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
	"golang.org/x/exp/constraints"
)

// IO represents a packet IO direction. Implementations of this interface are Reader and Writer. Reader reads
// data from the input stream into the pointers passed, whereas Writer writes the values the pointers point to
// to the output stream.
type IO interface {
	Uint16(x *uint16)
	Int16(x *int16)
	Uint32(x *uint32)
	Int32(x *int32)
	BEInt32(x *int32)
	Uint64(x *uint64)
	Int64(x *int64)
	Float32(x *float32)
	Float64(x *float64)
	Uint8(x *uint8)
	Int8(x *int8)
	Bool(x *bool)
	Varint64(x *int64)
	Varuint64(x *uint64)
	Varint32(x *int32)
	Varuint32(x *uint32)
	// ActorRuntimeID and ActorUniqueID mark entity identifiers in packet marshaling.
	ActorRuntimeID(x *uint64)
	ActorRuntimeIDVarint64(x *int64)
	ActorRuntimeIDVaruint32(x *uint32)
	ActorUniqueID(x *int64)
	ActorUniqueIDInt64(x *int64)
	ActorUniqueIDUint64(x *uint64)
	ActorUniqueIDVaruint64(x *uint64)
	String(x *string)
	StringUTF(x *string)
	ByteSlice(x *[]byte)
	Vec3(x *mgl32.Vec3)
	Vec2(x *mgl32.Vec2)
	BlockPos(x *BlockPos)
	ChunkPos(x *ChunkPos)
	SubChunkPos(x *SubChunkPos)
	SoundPos(x *mgl32.Vec3)
	ByteFloat(x *float32)
	Bytes(p *[]byte)
	NBT(m *map[string]any, encoding nbt.Encoding)
	NBTList(m *[]any, encoding nbt.Encoding)
	UUID(x *uuid.UUID)
	RGB(x *color.RGBA)
	RGBA(x *color.RGBA)
	BEARGB(x *color.RGBA)
	Int32RGBA(x *color.RGBA)
	EntityMetadata(x *EntityMetadata)
	Item(x *ItemStack)
	ItemInstance(i *ItemInstance)
	StackRequestItem(x *StackRequestItem)
	ItemDescriptorCount(i *ItemDescriptorCount)
	StackRequestAction(x *StackRequestAction)
	MaterialReducer(x *MaterialReducer)
	EventType(x *Event)
	EventOrdinal(x *Event)
	TransactionDataType(x *InventoryTransactionData)
	PlayerInventoryAction(x *UseItemTransactionData)
	GameRule(x *GameRule)
	AbilityValue(x *any)
	Bitset(x *Bitset, size int)
	PackSetting(x *PackSetting)
	ShapeData(x *ShapeData)

	ShieldID() int32
	UnknownEnumOption(value any, enum string)
	InvalidValue(value any, forField, reason string)
}

// Marshaler is a type that can be written to or read from an IO.
type Marshaler interface {
	Marshal(r IO)
}

// Slice reads/writes a slice of T with a varuint32 prefix.
func Slice[T any, S ~*[]T, A PtrMarshaler[T]](r IO, x S) {
	count := uint32(len(*x))
	r.Varuint32(&count)
	SliceOfLen[T, S, A](r, count, x)
}

// SliceUint8Length reads/writes a slice of T with a uint8 prefix.
func SliceUint8Length[T any, S *[]T, A PtrMarshaler[T]](r IO, x S) {
	count := uint8(len(*x))
	r.Uint8(&count)
	SliceOfLen[T, S, A](r, uint32(count), x)
}

// SliceUint32Length reads/writes a slice of T with a uint32 prefix.
func SliceUint32Length[T any, S ~*[]T, A PtrMarshaler[T]](r IO, x S) {
	count := uint32(len(*x))
	r.Uint32(&count)
	SliceOfLen[T, S, A](r, count, x)
}

// FuncSliceUint32Length reads/writes a slice of T using function f with a uint32 length prefix.
func FuncSliceUint32Length[T any, S ~*[]T](r IO, x S, f func(*T)) {
	count := uint32(len(*x))
	r.Uint32(&count)
	FuncSliceOfLen(r, count, x, f)
}

// FuncSlice reads/writes a slice of T using function f with a varuint32 length prefix.
func FuncSlice[T any, S ~*[]T](r IO, x S, f func(*T)) {
	count := uint32(len(*x))
	r.Varuint32(&count)
	FuncSliceOfLen(r, count, x, f)
}

// FuncIOSlice reads/writes a slice of T using a function f with a varuint32 length prefix.
func FuncIOSlice[T any, S ~*[]T](r IO, x S, f func(IO, *T)) {
	FuncSlice(r, x, func(v *T) {
		f(r, v)
	})
}

const maxSliceLength = 1024

// SliceOfLen reads/writes the elements of a slice of type T with length l.
func SliceOfLen[T any, S ~*[]T, A PtrMarshaler[T]](r IO, l uint32, x S) {
	limit, ok := r.(sliceReader)
	if ok {
		limit.SliceLength(l, maxSliceLength)
		*x = make([]T, l)
	}

	for i := uint32(0); i < l; i++ {
		A(&(*x)[i]).Marshal(r)
	}
}

// FuncSliceOfLen reads/writes the elements of a slice of type T with length l using func f.
func FuncSliceOfLen[T any, S ~*[]T](r IO, l uint32, x S, f func(*T)) {
	limit, ok := r.(sliceReader)
	if ok {
		limit.SliceLength(l, maxSliceLength)
		*x = make([]T, l)
	}

	for i := uint32(0); i < l; i++ {
		f(&(*x)[i])
	}
}

type sliceReader interface {
	SliceLength(value uint32, max uint32)
}

// FuncIOSliceOfLen reads/writes the elements of a slice of type T with length l using func f.
func FuncIOSliceOfLen[T any, S ~*[]T](r IO, l uint32, x S, f func(IO, *T)) {
	FuncSliceOfLen(r, l, x, func(v *T) {
		f(r, v)
	})
}

// PtrMarshaler represents a type that implements Marshaler for its pointer.
type PtrMarshaler[T any] interface {
	Marshaler
	*T
}

// Single reads/writes a single Marshaler x.
func Single[T any, S PtrMarshaler[T]](r IO, x S) {
	x.Marshal(r)
}

// IntegerFunc reads/writes a value of type S using f, converting between S and the wire type W.
func IntegerFunc[S, W constraints.Integer](x *S, f func(*W)) {
	w := W(*x)
	f(&w)
	*x = S(w)
}

// Optional is an optional type in the protocol. If not set, only a false bool is written. If set, a true bool is
// written and the Marshaler.
type Optional[T any] struct {
	set bool
	val T
}

// Option creates an Optional[T] with the value passed.
func Option[T any](val T) Optional[T] {
	return Optional[T]{set: true, val: val}
}

// Value returns the value set in the Optional. If no value was set, false is returned.
func (o Optional[T]) Value() (T, bool) {
	return o.val, o.set
}

// OptionalFunc reads/writes an Optional[T].
func OptionalFunc[T any](r IO, x *Optional[T], f func(*T)) any {
	r.Bool(&x.set)
	if x.set {
		f(&x.val)
	}
	return x
}

// StringEnum is an integer enum that is sent on the wire as the name of its value.
type StringEnum[T constraints.Integer] struct {
	enum   string
	names  []string
	values map[string]T
}

// NewStringEnum returns a StringEnum in which names[v] is the name of value v, for the values from first up to end.
// It panics unless each of those values has a name of its own that is not a number.
func NewStringEnum[T constraints.Integer](enum string, first, end T, names []string) StringEnum[T] {
	if uint64(len(names)) != uint64(end) || uint64(first) >= uint64(end) {
		panic(fmt.Sprintf("protocol: %v has values [%v, %v) but %v names", enum, first, end, len(names)))
	}
	e := StringEnum[T]{enum: enum, names: slices.Clone(names), values: make(map[string]T, len(names))}
	for v, name := range e.names {
		_, dup := e.values[name]
		switch {
		case uint64(v) < uint64(first):
			if name != "" {
				panic(fmt.Sprintf("protocol: %v value %v is before the first value but has a name", enum, v))
			}
		case name == "":
			panic(fmt.Sprintf("protocol: %v value %v has no name", enum, v))
		case strings.Trim(name, "-0123456789") == "":
			panic(fmt.Sprintf("protocol: %v value %v has the number %q as its name", enum, v, name))
		case dup:
			panic(fmt.Sprintf("protocol: %v name %q is used twice", enum, name))
		default:
			e.values[name] = T(v)
		}
	}
	return e
}

// Marshal reads/writes x as its name. Writing a value without a name fails like reading an unknown name.
func (e StringEnum[T]) Marshal(r IO, x *T) {
	var name string
	if i := uint64(*x); i < uint64(len(e.names)) {
		name = e.names[i]
	}
	// Names are never numbers, so an unnamed value fails and the error shows it.
	if name == "" && *x < 0 {
		name = strconv.FormatInt(int64(*x), 10)
	} else if name == "" {
		name = strconv.FormatUint(uint64(*x), 10)
	}
	r.String(&name)
	v, ok := e.values[name]
	if !ok {
		r.InvalidValue(name, e.enum, "unknown name")
		return
	}
	if *x != v { // Writing leaves x untouched, so a packet can be written from several goroutines.
		*x = v
	}
}

// OptionalMarshaler reads/writes an Optional assuming *T implements Marshaler.
func OptionalMarshaler[T any, A PtrMarshaler[T]](r IO, x *Optional[T]) {
	r.Bool(&x.set)
	if x.set {
		A(&x.val).Marshal(r)
	}
}
