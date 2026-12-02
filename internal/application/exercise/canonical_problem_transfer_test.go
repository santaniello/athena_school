package exercise

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainexercise "github.com/santaniello/athena/internal/domain/exercise"
)

const validExportFile = `{"version":1,"problems":[{"name":{"en":"URL shortener","pt":"Encurtador de URL"},` +
	`"summary":{"en":"Short links.","pt":"Links curtos."},"level":"BEGINNER",` +
	`"core":["Create a short URL","Redirect it"],` +
	`"scale":{"BEGINNER":"10 million URLs","INTERMEDIATE":"1 billion URLs","ADVANCED":"100 billion URLs"}}]}`

func TestCanonicalProblemService_Export_writesOnlyTheDefinitionsInAVersionedFile(t *testing.T) {
	// Given a registered problem
	service, repo := newProblemService(t)
	ctx := context.Background()
	repo.EXPECT().List(ctx).Return([]domainexercise.CanonicalProblem{shortenerFromFile()}, nil)

	// When exporting
	data, err := service.Export(ctx)

	// Then the file has the version and the definition, without id or time
	require.NoError(t, err)
	assert.JSONEq(t, validExportFile, string(data))
}

func TestCanonicalProblemService_Export_ofNoProblemsIsAValidEmptyFile(t *testing.T) {
	service, repo := newProblemService(t)
	ctx := context.Background()
	repo.EXPECT().List(ctx).Return(nil, nil)

	data, err := service.Export(ctx)

	require.NoError(t, err)
	assert.JSONEq(t, `{"version":1,"problems":[]}`, string(data))
}

func TestCanonicalProblemService_Export_returnsTheRepositoryError(t *testing.T) {
	service, repo := newProblemService(t)
	ctx := context.Background()
	boom := errors.New("disk")
	repo.EXPECT().List(ctx).Return(nil, boom)

	_, err := service.Export(ctx)

	assert.ErrorIs(t, err, boom)
}

func TestCanonicalProblemService_Import_registersEachProblemWithANewID(t *testing.T) {
	// Given a valid file
	service, repo := newProblemService(t)
	ctx := context.Background()
	repo.EXPECT().Create(ctx, shortenerFromFile()).Return(nil)

	// When importing it
	report, err := service.Import(ctx, []byte(validExportFile))

	// Then the problem is stored with the assigned id and reported as imported
	require.NoError(t, err)
	assert.Equal(t, ImportReport{
		Imported: 1,
		Items:    []ImportItem{{Name: "URL shortener", Status: ImportStatusImported}},
	}, report)
}

func TestCanonicalProblemService_Import_skipsANameThatExistsAndKeepsGoing(t *testing.T) {
	// Given a file with two problems, the first one already registered
	service, repo := newProblemService(t)
	ctx := context.Background()
	file := `{"version":1,"problems":[` + problemJSON("Taken", "Ocupado") + `,` + problemJSON("Fresh", "Novo") + `]}`
	repo.EXPECT().Create(ctx, problemNamed("Taken", "Ocupado")).Return(domainexercise.ErrCanonicalProblemNameTaken)
	repo.EXPECT().Create(ctx, problemNamed("Fresh", "Novo")).Return(nil)

	// When importing
	report, err := service.Import(ctx, []byte(file))

	// Then the repeated one is skipped and the other is imported
	require.NoError(t, err)
	assert.Equal(t, 1, report.Imported)
	assert.Equal(t, 1, report.Skipped)
	assert.Equal(t, 0, report.Invalid)
	assert.Equal(t, []ImportItem{
		{Name: "Taken", Status: ImportStatusSkipped},
		{Name: "Fresh", Status: ImportStatusImported},
	}, report.Items)
}

func TestCanonicalProblemService_Import_reportsAnInvalidProblemWithItsRule(t *testing.T) {
	// Given a file whose only problem has a single core line
	service, _ := newProblemService(t)
	file := `{"version":1,"problems":[{"name":{"en":"Bad","pt":"Ruim"},"summary":{"en":"s","pt":"s"},` +
		`"level":"BEGINNER","core":["only one"],"scale":{"BEGINNER":"a","INTERMEDIATE":"b","ADVANCED":"c"}}]}`

	// When importing
	report, err := service.Import(context.Background(), []byte(file))

	// Then it is reported invalid with the failing rule and nothing is stored
	require.NoError(t, err)
	assert.Equal(t, 1, report.Invalid)
	require.Len(t, report.Items, 1)
	assert.Equal(t, "Bad", report.Items[0].Name)
	assert.Equal(t, ImportStatusInvalid, report.Items[0].Status)
	assert.NotEmpty(t, report.Items[0].Reason)
}

func TestCanonicalProblemService_Import_stopsOnAnUnexpectedStorageError(t *testing.T) {
	service, repo := newProblemService(t)
	ctx := context.Background()
	boom := errors.New("disk full")
	repo.EXPECT().Create(ctx, shortenerFromFile()).Return(boom)

	_, err := service.Import(ctx, []byte(validExportFile))

	assert.ErrorIs(t, err, boom)
}

func TestCanonicalProblemService_Import_refusesAFileItCannotUse(t *testing.T) {
	service, _ := newProblemService(t)

	_, notJSON := service.Import(context.Background(), []byte("not json"))
	_, wrongVersion := service.Import(context.Background(), []byte(`{"version":2,"problems":[]}`))
	_, noVersion := service.Import(context.Background(), []byte(`{"problems":[]}`))

	assert.ErrorIs(t, notJSON, ErrInvalidExportFile)
	assert.ErrorIs(t, wrongVersion, ErrUnsupportedExportVersion)
	assert.ErrorIs(t, noVersion, ErrUnsupportedExportVersion)
}

func TestCanonicalProblemService_Import_refusesAnEnvelopeWithoutTheProblemsArray(t *testing.T) {
	service, _ := newProblemService(t)

	_, missing := service.Import(context.Background(), []byte(`{"version":1}`))
	_, null := service.Import(context.Background(), []byte(`{"version":1,"problems":null}`))
	empty, err := service.Import(context.Background(), []byte(`{"version":1,"problems":[]}`))

	assert.ErrorIs(t, missing, ErrInvalidExportFile)
	assert.ErrorIs(t, null, ErrInvalidExportFile)
	require.NoError(t, err)
	assert.Equal(t, ImportReport{Items: []ImportItem{}}, empty)
}

func problemJSON(en, pt string) string {
	return `{"name":{"en":"` + en + `","pt":"` + pt + `"},"summary":{"en":"s","pt":"s"},"level":"BEGINNER",` +
		`"core":["a","b"],"scale":{"BEGINNER":"x","INTERMEDIATE":"y","ADVANCED":"z"}}`
}

func problemNamed(en, pt string) domainexercise.CanonicalProblem {
	return domainexercise.CanonicalProblem{
		ID:        "problem-1",
		Name:      domainexercise.LocalizedName{EN: en, PT: pt},
		Summary:   domainexercise.LocalizedName{EN: "s", PT: "s"},
		Level:     domainexercise.DifficultyBeginner,
		Core:      []string{"a", "b"},
		Scale:     map[domainexercise.Difficulty]string{domainexercise.DifficultyBeginner: "x", domainexercise.DifficultyIntermediate: "y", domainexercise.DifficultyAdvanced: "z"},
		CreatedAt: fixedNow,
	}
}

func shortenerFromFile() domainexercise.CanonicalProblem {
	problem := urlShortenerProblemRegistered()
	problem.Scale = map[domainexercise.Difficulty]string{
		domainexercise.DifficultyBeginner:     "10 million URLs",
		domainexercise.DifficultyIntermediate: "1 billion URLs",
		domainexercise.DifficultyAdvanced:     "100 billion URLs",
	}
	return problem
}
