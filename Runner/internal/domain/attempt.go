package domain

type NetworkProfile string

const (
	NetworkIsolated NetworkProfile = "isolated"
	NetworkNAT      NetworkProfile = "nat"
)

type Attempt struct {
	CheckpointRef
	Repository  string
	Revision    string
	Network     NetworkProfile
	CheckScript []byte
	Environment []byte
	WorkerImage string
}
