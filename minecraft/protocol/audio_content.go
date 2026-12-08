package protocol

const (
	AudioContentPlaybackTypeMusic = iota
	AudioContentPlaybackTypeSound
	AudioContentPlaybackTypeConcurrentMusic

	// audioContentPlaybackTypeEnd follows the last playback type. Add new ones above it.
	audioContentPlaybackTypeEnd
)

var audioContentPlaybackTypes = NewStringEnum[uint8]("audio content playback type", 0, audioContentPlaybackTypeEnd, []string{
	AudioContentPlaybackTypeMusic:           "music",
	AudioContentPlaybackTypeSound:           "sound",
	AudioContentPlaybackTypeConcurrentMusic: "concurrentmusic",
})

// AudioContentPlaybackType encodes/decodes an AudioContentPlaybackType* constant as its wire name.
func AudioContentPlaybackType(r IO, x *uint8) {
	audioContentPlaybackTypes.Marshal(r, x)
}

// AudioContentRegistrationEntry is an entry sent by the client in the ServerboundRegisterAudioContent packet
// to register service signed audio content for the session.
type AudioContentRegistrationEntry struct {
	// AudioContentID is the ID of the audio content that is registered.
	AudioContentID string
	// SharedMetadata is a compact JWT holding signed metadata shared between the client and server.
	SharedMetadata string
	// ServerContent is a compact JWT holding signed content intended for the server.
	ServerContent string
	// PlaybackContent is a compact JWT holding signed content used to play back the audio.
	PlaybackContent string
}

// Marshal encodes/decodes an AudioContentRegistrationEntry.
func (x *AudioContentRegistrationEntry) Marshal(r IO) {
	r.String(&x.AudioContentID)
	r.String(&x.SharedMetadata)
	r.String(&x.ServerContent)
	r.String(&x.PlaybackContent)
}

const (
	MusicPlaybackStateLocal = iota
	MusicPlaybackStateOnline
	MusicPlaybackStateNotFound
	MusicPlaybackStatePending

	// musicPlaybackStateEnd follows the last state. Add new ones above it.
	musicPlaybackStateEnd
)

var musicPlaybackStates = NewStringEnum[uint8]("music playback state", 0, musicPlaybackStateEnd, []string{
	MusicPlaybackStateLocal:    "local",
	MusicPlaybackStateOnline:   "online",
	MusicPlaybackStateNotFound: "notfound",
	MusicPlaybackStatePending:  "pending",
})

// MusicPlaybackState encodes/decodes a MusicPlaybackState* constant as its wire name.
func MusicPlaybackState(r IO, x *uint8) {
	musicPlaybackStates.Marshal(r, x)
}

// MusicPlaybackFailureEntry describes a music disc that could not be played.
type MusicPlaybackFailureEntry struct {
	// State is the playback state of the disc. It is one of the MusicPlaybackState* constants.
	State uint8
	// Description is the description of the song that failed to play.
	Description string
}

// Marshal encodes/decodes a MusicPlaybackFailureEntry.
func (x *MusicPlaybackFailureEntry) Marshal(r IO) {
	MusicPlaybackState(r, &x.State)
	r.String(&x.Description)
}
