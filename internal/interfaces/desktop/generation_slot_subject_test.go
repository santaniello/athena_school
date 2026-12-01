package desktop

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGenerationSlot_knowsWhichSubjectItIsGeneratingFor(t *testing.T) {
	// Given a slot reserved for a problem
	var slot generationSlot
	_, release, ok := slot.beginFor(context.Background(), "problem-1")
	assert.True(t, ok)

	// Then it is busy with that problem only
	assert.True(t, slot.busyWith("problem-1"))
	assert.False(t, slot.busyWith("problem-2"))
	assert.False(t, slot.busyWith(""))

	// And a second generation is refused
	_, _, again := slot.beginFor(context.Background(), "problem-2")
	assert.False(t, again)

	// And once released it is busy with nothing
	release()
	assert.False(t, slot.busyWith("problem-1"))
}

func TestGenerationSlot_aGenerationWithNoSubjectIsBusyWithNoProblem(t *testing.T) {
	var slot generationSlot
	_, release, ok := slot.begin(context.Background())
	assert.True(t, ok)
	defer release()

	assert.False(t, slot.busyWith("problem-1"))
}
