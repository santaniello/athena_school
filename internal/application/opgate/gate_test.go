package opgate_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/santaniello/athena/internal/application/opgate"
)

const testTimeout = 5 * time.Second

func boundedContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	t.Cleanup(cancel)
	return ctx
}

func TestBegin_givesAContextThatOutlivesTheOperation(t *testing.T) {
	// Given an operation that has ended
	gate := opgate.New()
	ctx, done := gate.Begin(context.Background())
	done()

	// Then what it left running in the background is not cancelled
	assert.NoError(t, ctx.Err())
}

func TestSuspendOperations_returnsAtOnceWhenNothingRuns(t *testing.T) {
	// Given a gate that has never been used, and one whose operations ended
	used := opgate.New()
	_, done := used.Begin(context.Background())
	done()

	for _, gate := range []*opgate.Gate{opgate.New(), used} {
		// When suspending
		_, err := gate.SuspendOperations(boundedContext(t))

		// Then there is nothing to wait for
		require.NoError(t, err)
	}
}

func TestSuspendOperations_cancelsTheRunningOperationsAndWaitsForAllOfThem(t *testing.T) {
	// Given two running operations
	gate := opgate.New()
	firstCtx, firstDone := gate.Begin(context.Background())
	secondCtx, secondDone := gate.Begin(context.Background())
	suspended := make(chan error, 1)

	// When suspending
	go func() {
		_, err := gate.SuspendOperations(boundedContext(t))
		suspended <- err
	}()

	// Then both are cancelled
	<-firstCtx.Done()
	<-secondCtx.Done()
	assert.ErrorIs(t, context.Cause(firstCtx), opgate.ErrSuspended)

	// And it waits until the last one returned, not only the first; ending an
	// operation twice counts once
	firstDone()
	firstDone()
	select {
	case <-suspended:
		t.Fatal("it did not wait for the second operation")
	case <-time.After(50 * time.Millisecond):
	}
	secondDone()
	assert.NoError(t, <-suspended)
}

func TestSuspendOperations_makesNewOperationsStartCancelledUntilItIsResumed(t *testing.T) {
	// Given a suspended gate
	for _, name := range []string{"never used", "used before"} {
		t.Run(name, func(t *testing.T) {
			gate := opgate.New()
			if name == "used before" {
				_, done := gate.Begin(context.Background())
				done()
			}
			resume, err := gate.SuspendOperations(boundedContext(t))
			require.NoError(t, err)

			// When beginning operations before and after the resume
			during, duringDone := gate.Begin(context.Background())
			duringDone()
			resume()
			resume()
			after, afterDone := gate.Begin(context.Background())
			defer afterDone()

			// Then only the later one can work, and the earlier stays cancelled
			require.ErrorIs(t, context.Cause(during), opgate.ErrSuspended)
			assert.NoError(t, after.Err())
		})
	}
}

func TestSuspendOperations_givesUpAndResumesWhenAnOperationDoesNotEnd(t *testing.T) {
	// Given an operation that ignores the cancellation
	gate := opgate.New()
	_, done := gate.Begin(context.Background())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// When suspending with a wait that ends
	_, err := gate.SuspendOperations(ctx)

	// Then the wait's error is returned and new operations run again
	require.ErrorIs(t, err, context.Canceled)
	next, nextDone := gate.Begin(context.Background())
	require.NoError(t, next.Err())
	nextDone()

	// And the late operation can still end, after which a suspension succeeds
	done()
	_, err = gate.SuspendOperations(boundedContext(t))
	assert.NoError(t, err)
}

func TestSuspendOperations_refusesASecondSuspension(t *testing.T) {
	// Given a suspended gate
	gate := opgate.New()
	_, err := gate.SuspendOperations(boundedContext(t))
	require.NoError(t, err)

	// When suspending again
	_, err = gate.SuspendOperations(boundedContext(t))

	// Then it is refused
	assert.ErrorIs(t, err, opgate.ErrSuspended)
}
