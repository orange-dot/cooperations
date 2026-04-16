package stream

import "testing"

func TestSignalDoneBuffersCompletion(t *testing.T) {
	s := NewWorkflowStream()

	s.SignalDone()

	select {
	case <-s.Done:
	default:
		t.Fatal("expected done signal to remain available to a later receiver")
	}
}
