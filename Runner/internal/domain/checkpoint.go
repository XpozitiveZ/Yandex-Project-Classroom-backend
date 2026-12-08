package domain

import "regexp"

var checkpointIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

type CheckpointRef struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
}

func (ref CheckpointRef) Valid() bool {
	return checkpointIDPattern.MatchString(ref.ID) && ref.Version > 0
}

type PreparationProgress struct {
	CheckpointRef
	ProvisioningStatus string `json:"provisioning_status"`
}
