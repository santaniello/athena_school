package exercise

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	domainexercise "github.com/santaniello/athena/internal/domain/exercise"
)

// problemExportVersion is the version of the export file format.
const problemExportVersion = 1

// ImportStatus is what happened to one problem of an import file.
type ImportStatus string

const (
	// ImportStatusImported means the problem was registered.
	ImportStatusImported ImportStatus = "imported"
	// ImportStatusSkipped means a problem with the same name already exists.
	ImportStatusSkipped ImportStatus = "skipped"
	// ImportStatusInvalid means the problem breaks a registration rule.
	ImportStatusInvalid ImportStatus = "invalid"
)

// ImportItem is the outcome for one problem of the file. Reason is set only
// for an invalid problem.
type ImportItem struct {
	Name   string
	Status ImportStatus
	Reason string
}

// ImportReport summarizes an import, one item per problem in file order.
type ImportReport struct {
	Imported int
	Skipped  int
	Invalid  int
	Items    []ImportItem
}

type exportFile struct {
	Version  int               `json:"version"`
	Problems []exportedProblem `json:"problems"`
}

// importEnvelope reads a file with Problems as a pointer, so a missing or null
// "problems" can be told apart from an empty array.
type importEnvelope struct {
	Version  int                `json:"version"`
	Problems *[]exportedProblem `json:"problems"`
}

// exportedProblem carries only the definition: no id, no time, no challenge.
type exportedProblem struct {
	Name    exportedName                         `json:"name"`
	Summary exportedName                         `json:"summary"`
	Level   domainexercise.Difficulty            `json:"level"`
	Core    []string                             `json:"core"`
	Scale   map[domainexercise.Difficulty]string `json:"scale"`
}

type exportedName struct {
	EN string `json:"en"`
	PT string `json:"pt"`
}

// Export serializes the definitions of every registered problem. Challenges,
// rubrics, attempts and History do not travel.
// See specs/phases/phase-07-improve-arch-lab/07-problem-export-import.md.
func (s *CanonicalProblemService) Export(ctx context.Context) ([]byte, error) {
	problems, err := s.problems.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("exercise: listing problems to export: %w", err)
	}
	file := exportFile{Version: problemExportVersion, Problems: make([]exportedProblem, 0, len(problems))}
	for _, problem := range problems {
		file.Problems = append(file.Problems, exportedProblem{
			Name:    exportedName{EN: problem.Name.EN, PT: problem.Name.PT},
			Summary: exportedName{EN: problem.Summary.EN, PT: problem.Summary.PT},
			Level:   problem.Level,
			Core:    problem.Core,
			Scale:   problem.Scale,
		})
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("exercise: encoding problem export: %w", err)
	}
	return data, nil
}

// Import registers each problem of an export file through the same rules as
// Register. A name that already exists is skipped and an invalid problem is
// reported, neither stops the others. An unexpected storage error stops the
// import. Nothing is generated: the challenges are created on Start.
func (s *CanonicalProblemService) Import(ctx context.Context, data []byte) (ImportReport, error) {
	var file importEnvelope
	if err := json.Unmarshal(data, &file); err != nil {
		return ImportReport{}, fmt.Errorf("%w: %v", ErrInvalidExportFile, err)
	}
	if file.Version != problemExportVersion {
		return ImportReport{}, fmt.Errorf("%w: %d", ErrUnsupportedExportVersion, file.Version)
	}
	if file.Problems == nil {
		return ImportReport{}, fmt.Errorf("%w: problems is missing", ErrInvalidExportFile)
	}
	report := ImportReport{Items: make([]ImportItem, 0, len(*file.Problems))}
	for _, exported := range *file.Problems {
		item, err := s.importOne(ctx, exported)
		if err != nil {
			return report, err
		}
		switch item.Status {
		case ImportStatusImported:
			report.Imported++
		case ImportStatusSkipped:
			report.Skipped++
		case ImportStatusInvalid:
			report.Invalid++
		}
		report.Items = append(report.Items, item)
	}
	return report, nil
}

func (s *CanonicalProblemService) importOne(ctx context.Context, exported exportedProblem) (ImportItem, error) {
	item := ImportItem{Name: exported.Name.EN}
	_, err := s.Register(ctx, RegisterCanonicalProblemInput{
		Name:    domainexercise.LocalizedName{EN: exported.Name.EN, PT: exported.Name.PT},
		Summary: domainexercise.LocalizedName{EN: exported.Summary.EN, PT: exported.Summary.PT},
		Level:   exported.Level,
		Core:    exported.Core,
		Scale:   exported.Scale,
	})
	var invalid *domainexercise.InvalidCanonicalProblemError
	switch {
	case err == nil:
		item.Status = ImportStatusImported
	case errors.Is(err, domainexercise.ErrCanonicalProblemNameTaken):
		item.Status = ImportStatusSkipped
	case errors.As(err, &invalid):
		item.Status = ImportStatusInvalid
		item.Reason = invalid.Rule
	default:
		return item, err
	}
	return item, nil
}
