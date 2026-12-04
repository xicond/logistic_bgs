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
	ActivityID         uint   `json:"activity_id"`
	ActivityIDs        []uint `json:"activity_ids,omitempty"`
	AWB                string `json:"awb"`
	IsMultiInstruction bool   `json:"is_multi_instruction,omitempty"`
}

// NewCargoTrackTask creates an asynq.Task for cargo tracking.
// Can be called as:
//
//	tasks.NewCargoTrackTask("618-56360894")
//	tasks.NewCargoTrackTask("618-56360894", activityID)
//	tasks.NewCargoTrackTask("618-56360894", activityID1, activityID2, ...)
func NewCargoTrackTask(awb string, activityIDs ...uint) *asynq.Task {
	var actID uint
	if len(activityIDs) > 0 {
		actID = activityIDs[0]
	}
	return NewCargoTrackTaskWithPayload(CargoTrackPayload{
		ActivityID:         actID,
		ActivityIDs:        activityIDs,
		AWB:                awb,
		IsMultiInstruction: len(activityIDs) > 1,
	})
}

// NewCargoTrackTaskWithPayload creates an asynq.Task for cargo tracking from an explicit payload.
func NewCargoTrackTaskWithPayload(p CargoTrackPayload) *asynq.Task {
	if p.ActivityID == 0 && len(p.ActivityIDs) > 0 {
		p.ActivityID = p.ActivityIDs[0]
	}
	payload, _ := json.Marshal(p)
	return asynq.NewTask(TypeCargoTrack, payload, asynq.Queue(QueueCargoTrack))
}
