package provider

import "fmt"

type FinishReasonError struct {
	Reason string
}

func (e *FinishReasonError) Error() string {
	return fmt.Sprintf("generation did not finish normally: %s", e.Reason)
}
