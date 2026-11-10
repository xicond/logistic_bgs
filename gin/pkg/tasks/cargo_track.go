package tasks

import (
	"encoding/json"

	"github.com/hibiken/asynq"
)

const (
	// TypeCargoTrack is the task type name for cargo AWB tracking
	TypeCargoTrack = "cargo:track"
	// QueueCargoTrack is the queue name for cargo tracking tasks
	QueueCargoTrack = "cargo_track"
)

// CargoTrackPayload represents the payload delivered to the worker.
type CargoTrackPayload struct {
	ActivityID uint   `json:"activity_id"`
	AWB        string `json:"awb"`
}

// NewCargoTrackTask creates an asynq.Task for cargo tracking.
// Can be called as:
//   tasks.NewCargoTrackTask("618-56360894")
//   tasks.NewCargoTrackTask("618-56360894", activityID)
func NewCargoTrackTask(awb string, activityIDs ...uint) *asynq.Task {
	var actID uint
	if len(activityIDs) > 0 {
		actID = activityIDs[0]
	}
	payload, _ := json.Marshal(CargoTrackPayload{
		ActivityID: actID,
		AWB:        awb,
	})
	return asynq.NewTask(TypeCargoTrack, payload, asynq.Queue(QueueCargoTrack))
}
