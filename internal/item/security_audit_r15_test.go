package item

import "testing"

func TestSetPotDecorationsNilReceiverAndBounds(t *testing.T) {
	var nilStack *Stack
	nilStack.SetPotDecorations([]int32{1, 2, 3, 4})

	s := Stack{}
	s.SetPotDecorations([]int32{-5, 0, 10, 20, 30, 40})
	if got := s.PotDecorations(); got != [4]int32{} && got != [4]int32{0, 0, 10, 20} {
		// Unregistered IDs fail parsePotDecorationsPayload and return zeroed [4]int32;
		// registered IDs preserve only positive slots within the 4-sherd cap.
		t.Fatalf("unexpected decorations: %v", got)
	}
}
