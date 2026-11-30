package exercise

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
)

// ErrCanonicalProblemNotFound is returned when no canonical problem has the id.
var ErrCanonicalProblemNotFound = errors.New("canonical problem not found")

// ErrInvalidCanonicalProblem is returned, wrapped with the failing rule, when a
// canonical problem breaks one of its rules.
var ErrInvalidCanonicalProblem = errors.New("invalid canonical problem")

// InvalidCanonicalProblemError is the concrete ErrInvalidCanonicalProblem: it
// names the field that broke a rule so the form can mark it.
type InvalidCanonicalProblemError struct {
	Field string // id, name, summary, level, core or scale
	Rule  string
}

func (e *InvalidCanonicalProblemError) Error() string {
	return fmt.Sprintf("%s: %s", ErrInvalidCanonicalProblem, e.Rule)
}

// Is makes errors.Is(err, ErrInvalidCanonicalProblem) true.
func (e *InvalidCanonicalProblemError) Is(target error) bool {
	return target == ErrInvalidCanonicalProblem
}

// ErrCanonicalProblemNameTaken is returned by CanonicalProblemRepository.Create
// when either name matches a name of an existing problem.
var ErrCanonicalProblemNameTaken = errors.New("a canonical problem with this name already exists")

// Bounds of the core lines of a canonical problem.
const (
	minCanonicalCoreLines = 2
	maxCanonicalCoreLines = 4
)

// LocalizedName is a text in both assistant languages.
type LocalizedName struct {
	EN string
	PT string
}

// For returns the text in the given assistant language; anything but "pt"
// reads as English.
func (n LocalizedName) For(language string) string {
	if language == "pt" {
		return n.PT
	}
	return n.EN
}

// CanonicalProblem is a classic system-design interview problem the user
// registered. It is immutable: it is registered and deleted, never edited. Core
// and Scale are English and are only fed to the model. See
// specs/phases/phase-07-improve-arch-lab/04-registered-canonical-problems.md.
type CanonicalProblem struct {
	ID        string
	Name      LocalizedName
	Summary   LocalizedName // one line shown in the catalog row
	Level     Difficulty    // how demanding the classic problem is, shown as its tag in the catalog
	Core      []string      // what the system must do, 2 to 4 lines
	Scale     map[Difficulty]string
	CreatedAt time.Time
}

// DeletionImpact is what goes with a canonical problem when it is deleted.
type DeletionImpact struct {
	Challenges int
	Attempts   int
}

// NewCanonicalProblem validates and builds a canonical problem. It trims every
// text and copies core and scale, and returns ErrInvalidCanonicalProblem
// wrapped with the failing rule.
func NewCanonicalProblem(id string, name, summary LocalizedName, level Difficulty,
	core []string, scale map[Difficulty]string, now time.Time) (CanonicalProblem, error) {
	problem := CanonicalProblem{
		ID:        strings.TrimSpace(id),
		Name:      trimLocalized(name),
		Summary:   trimLocalized(summary),
		Level:     level,
		Core:      trimAll(core),
		Scale:     trimScale(scale),
		CreatedAt: now,
	}
	if err := problem.validate(); err != nil {
		return CanonicalProblem{}, err
	}
	return problem, nil
}

func (p CanonicalProblem) validate() error {
	switch {
	case p.ID == "":
		return invalidCanonical("id", "id is required")
	case p.Name.EN == "" || p.Name.PT == "":
		return invalidCanonical("name", "name is required in English and Portuguese")
	case p.Summary.EN == "" || p.Summary.PT == "":
		return invalidCanonical("summary", "summary is required in English and Portuguese")
	case !isCanonicalLevel(p.Level):
		return invalidCanonical("level", "level must be BEGINNER, INTERMEDIATE or ADVANCED")
	case len(p.Core) < minCanonicalCoreLines || len(p.Core) > maxCanonicalCoreLines:
		return invalidCanonical("core", fmt.Sprintf("core must have %d to %d lines", minCanonicalCoreLines, maxCanonicalCoreLines))
	case slices.Contains(p.Core, ""):
		return invalidCanonical("core", "core lines must not be blank")
	}
	return p.validateScale()
}

func (p CanonicalProblem) validateScale() error {
	if len(p.Scale) != len(canonicalLevels) {
		return invalidCanonical("scale", "scale must have exactly one line for beginner, intermediate and advanced")
	}
	for _, level := range canonicalLevels {
		if p.Scale[level] == "" {
			return invalidCanonical("scale", fmt.Sprintf("scale for %s is required", level))
		}
	}
	return nil
}

func invalidCanonical(field, rule string) error {
	return &InvalidCanonicalProblemError{Field: field, Rule: rule}
}

var canonicalLevels = []Difficulty{DifficultyBeginner, DifficultyIntermediate, DifficultyAdvanced}

func isCanonicalLevel(level Difficulty) bool {
	return slices.Contains(canonicalLevels, level)
}

// CanonicalProblemNameKey is the form a problem name is compared in: trimmed
// and case-folded the way strings.EqualFold folds, so two names have the same
// key exactly when they are equal ignoring case (strings.ToLower would keep
// "Search" and "ſearch" apart).
func CanonicalProblemNameKey(name string) string {
	return strings.Map(foldRune, strings.TrimSpace(name))
}

// foldRune is the smallest rune of the simple case-folding orbit of r.
func foldRune(r rune) rune {
	smallest := r
	for folded := unicode.SimpleFold(r); folded != r; folded = unicode.SimpleFold(folded) {
		if folded < smallest {
			smallest = folded
		}
	}
	return smallest
}

func trimLocalized(n LocalizedName) LocalizedName {
	return LocalizedName{EN: strings.TrimSpace(n.EN), PT: strings.TrimSpace(n.PT)}
}

func trimAll(lines []string) []string {
	trimmed := make([]string, len(lines))
	for i, line := range lines {
		trimmed[i] = strings.TrimSpace(line)
	}
	return trimmed
}

func trimScale(scale map[Difficulty]string) map[Difficulty]string {
	trimmed := make(map[Difficulty]string, len(scale))
	for level, line := range maps.All(scale) {
		trimmed[level] = strings.TrimSpace(line)
	}
	return trimmed
}
