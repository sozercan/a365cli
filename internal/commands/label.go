package commands

import (
	"errors"
	"fmt"
)

// LabelChange sets a file's sensitivity label, or removes it. The servers take
// an empty label ID to mean removal; here removal must be asked for by name.
type LabelChange struct {
	LabelID       NonEmpty `arg:"" optional:"" help:"Sensitivity label ID (from labels)"`
	Remove        bool     `help:"Remove the file's label instead of setting one"`
	Justification NonEmpty `help:"Justification, required when downgrading or removing a label" optional:""`
}

// Operation starts the operation for a file. The caller adds the service, the
// tool, and anything else that locates the file.
func (l LabelChange) Operation(fileID string) (Operation, error) {
	op := Operation{
		Args:    map[string]any{"fileId": fileID, "sensitivityLabelId": string(l.LabelID)},
		Preview: map[string]any{"fileId": fileID, "labelId": string(l.LabelID), "remove": l.Remove},
	}
	switch {
	case l.Remove && l.LabelID != "":
		return op, errors.New("pass either a label ID or --remove, not both")
	case l.Remove:
		op.Summary = fmt.Sprintf("remove the sensitivity label from file %s", fileID)
		op.Done = "Sensitivity label removed"
	case l.LabelID != "":
		op.Summary = fmt.Sprintf("set sensitivity label %s on file %s", string(l.LabelID), fileID)
		op.Done = "Sensitivity label set"
	default:
		return op, errors.New("pass a label ID to set, or --remove to remove the label")
	}
	SetNonEmpty(op.Args, "justificationText", l.Justification)
	return op, nil
}
