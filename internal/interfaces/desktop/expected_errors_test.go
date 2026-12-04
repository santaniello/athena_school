package desktop

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	applicationstudy "github.com/santaniello/athena/internal/application/study"
	domainquiz "github.com/santaniello/athena/internal/domain/quiz"
)

func TestExpectedErrors_whenTheErrorHasASpecificCode_isExpected(t *testing.T) {
	// Given errors the bindings answer with a specific code
	turnInProgress := applicationstudy.ErrStudyTurnInProgress
	quizNotFound := domainquiz.ErrQuizNotFound

	// When classifying them
	studyExpected := ExpectedStudyError(turnInProgress)
	quizExpected := ExpectedQuizError(quizNotFound)

	// Then both are expected
	assert.True(t, studyExpected)
	assert.True(t, quizExpected)
}

func TestExpectedErrors_whenTheErrorIsUnknown_isAFailure(t *testing.T) {
	// Given an error no binding maps
	unknown := errors.New("provider down")

	// When classifying it with every module
	classified := []bool{
		ExpectedStudyError(unknown), ExpectedExerciseError(unknown),
		ExpectedQuizError(unknown), ExpectedMindMapError(unknown),
	}

	// Then no module expects it
	assert.Equal(t, []bool{false, false, false, false}, classified)
}
