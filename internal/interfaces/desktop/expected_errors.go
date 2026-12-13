package desktop

// The functions below tell an error the bindings answer with a specific code (a validation or
// state error the user can act on) from an unexpected one. main.go hands them to the module
// tracers, so the operation log and the binding wrappers agree on what is a failure.

// ExpectedStudyError reports whether err is answered with a study error code.
func ExpectedStudyError(err error) bool { return errorCode(err) != "" }

// ExpectedExerciseError reports whether err is answered with a specific Arch Lab error code.
func ExpectedExerciseError(err error) bool { return toExerciseError(err).Code != exerciseCodeInternal }

// ExpectedQuizError reports whether err is answered with a specific quiz error code.
func ExpectedQuizError(err error) bool { return toQuizError(err).Code != quizCodeInternal }

// ExpectedMindMapError reports whether err is answered with a specific mind map error code.
func ExpectedMindMapError(err error) bool { return toMindMapError(err).Code != mindMapCodeInternal }

// ExpectedLearningSummaryError reports whether err is answered with a specific learning summary error code.
func ExpectedLearningSummaryError(err error) bool {
	return toLearningSummaryError(err).Code != learningSummaryCodeInternal
}
